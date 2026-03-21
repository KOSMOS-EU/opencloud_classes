package svc

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v3"

	"github.com/nuTechnologies/opencloud_classes/pkg/reva"
	"github.com/nuTechnologies/opencloud_classes/pkg/screencast"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		// TODO: Validate origin in production
		return true
	},
}

// HandleScreencastCast handles WebSocket connections for the teacher (publisher/caster).
// GET /ws/screencast/{roomCode}/cast
func (s *classesService) HandleScreencastCast(w http.ResponseWriter, r *http.Request) {
	roomCode := chi.URLParam(r, "roomCode")
	ctx := r.Context()

	// Get room from database
	dbRoom, err := s.store.GetScreencastRoomByCode(ctx, roomCode)
	if err != nil || dbRoom == nil {
		http.Error(w, "Room not found", http.StatusNotFound)
		return
	}

	// Verify instructor (from OIDC token in context)
	instructor := reva.GetUsername(ctx)
	if instructor == "" || instructor != dbRoom.InstructorID {
		http.Error(w, "Not authorized to cast in this room", http.StatusForbidden)
		return
	}

	// Upgrade to WebSocket
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to upgrade websocket")
		return
	}
	defer conn.Close()

	s.logger.Info().Str("room", roomCode).Str("instructor", instructor).Msg("caster connected")

	// Get or create room in manager
	room := s.screencastManager.GetRoom(roomCode)
	if room == nil {
		room = s.screencastManager.CreateRoom(roomCode, dbRoom.DistributionID, dbRoom.InstructorID)
	}

	// Create peer connection for publisher
	pc, err := webrtc.NewPeerConnection(s.screencastManager.GetWebRTCConfig())
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to create peer connection")
		sendWSError(conn, "PEER_ERROR", "Failed to create peer connection")
		return
	}
	defer pc.Close()

	// Track for forwarding to subscribers
	var localTrack *webrtc.TrackLocalStaticRTP
	var trackMu sync.Mutex

	// Handle incoming tracks from publisher
	pc.OnTrack(func(remoteTrack *webrtc.TrackRemote, receiver *webrtc.RTPReceiver) {
		s.logger.Info().
			Str("room", roomCode).
			Str("kind", remoteTrack.Kind().String()).
			Str("codec", remoteTrack.Codec().MimeType).
			Msg("received track from caster")

		// Create local track for forwarding
		trackMu.Lock()
		var err error
		localTrack, err = webrtc.NewTrackLocalStaticRTP(
			remoteTrack.Codec().RTPCodecCapability,
			remoteTrack.Kind().String(),
			"screencast",
		)
		if err != nil {
			s.logger.Error().Err(err).Msg("failed to create local track")
			trackMu.Unlock()
			return
		}
		room.SetPublisher(pc, localTrack)
		trackMu.Unlock()

		// Mark room as active
		s.store.UpdateScreencastRoomActive(ctx, roomCode, true)

		// Forward RTP packets
		buf := make([]byte, 1500)
		for {
			n, _, err := remoteTrack.Read(buf)
			if err != nil {
				s.logger.Debug().Err(err).Msg("track read ended")
				break
			}

			trackMu.Lock()
			if localTrack != nil {
				if _, err := localTrack.Write(buf[:n]); err != nil {
					s.logger.Debug().Err(err).Msg("track write error")
				}
			}
			trackMu.Unlock()
		}
	})

	// Handle ICE candidates
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		candidateJSON := c.ToJSON()
		msg, _ := screencast.NewCandidateMessage(candidateJSON)
		sendWSMessage(conn, msg)
	})

	// Handle connection state
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		s.logger.Info().Str("room", roomCode).Str("state", state.String()).Msg("caster connection state")
		if state == webrtc.PeerConnectionStateFailed || state == webrtc.PeerConnectionStateClosed {
			s.store.UpdateScreencastRoomActive(ctx, roomCode, false)
		}
	})

	// Process signaling messages
	for {
		_, rawMsg, err := conn.ReadMessage()
		if err != nil {
			s.logger.Debug().Err(err).Msg("caster websocket read error")
			break
		}

		var msg screencast.SignalingMessage
		if err := json.Unmarshal(rawMsg, &msg); err != nil {
			s.logger.Warn().Err(err).Msg("invalid signaling message")
			continue
		}

		switch msg.Type {
		case screencast.MsgTypeOffer:
			offer, err := msg.ParseOffer()
			if err != nil {
				s.logger.Warn().Err(err).Msg("invalid offer")
				continue
			}

			// Set remote description
			if err := pc.SetRemoteDescription(webrtc.SessionDescription{
				Type: webrtc.SDPTypeOffer,
				SDP:  offer.SDP,
			}); err != nil {
				s.logger.Error().Err(err).Msg("failed to set remote description")
				sendWSError(conn, "SDP_ERROR", "Failed to set offer")
				continue
			}

			// Create answer
			answer, err := pc.CreateAnswer(nil)
			if err != nil {
				s.logger.Error().Err(err).Msg("failed to create answer")
				sendWSError(conn, "SDP_ERROR", "Failed to create answer")
				continue
			}

			if err := pc.SetLocalDescription(answer); err != nil {
				s.logger.Error().Err(err).Msg("failed to set local description")
				continue
			}

			// Send answer
			answerMsg, _ := screencast.NewAnswerMessage(answer.SDP)
			sendWSMessage(conn, answerMsg)

		case screencast.MsgTypeCandidate:
			candidate, err := msg.ParseCandidate()
			if err != nil {
				s.logger.Warn().Err(err).Msg("invalid candidate")
				continue
			}

			sdpMid := candidate.SDPMid
			sdpMLineIndex := candidate.SDPMLineIndex
			if err := pc.AddICECandidate(webrtc.ICECandidateInit{
				Candidate:     candidate.Candidate,
				SDPMid:        &sdpMid,
				SDPMLineIndex: &sdpMLineIndex,
			}); err != nil {
				s.logger.Warn().Err(err).Msg("failed to add ICE candidate")
			}
		}
	}

	// Cleanup
	s.store.UpdateScreencastRoomActive(ctx, roomCode, false)
	s.logger.Info().Str("room", roomCode).Msg("caster disconnected")
}

// HandleScreencastView handles WebSocket connections for students (subscribers/viewers).
// GET /ws/screencast/{roomCode}/view
func (s *classesService) HandleScreencastView(w http.ResponseWriter, r *http.Request) {
	roomCode := chi.URLParam(r, "roomCode")
	ctx := r.Context()

	// Get room from database
	dbRoom, err := s.store.GetScreencastRoomByCode(ctx, roomCode)
	if err != nil || dbRoom == nil {
		http.Error(w, "Room not found", http.StatusNotFound)
		return
	}

	// Get student ID from token (query param or header)
	studentID := r.URL.Query().Get("student_id")
	if studentID == "" {
		// Try to get from portal auth context
		if sid, ok := ctx.Value(ctxKeyStudentID).(string); ok {
			studentID = sid
		}
	}
	if studentID == "" {
		studentID = "anonymous"
	}

	// Upgrade to WebSocket
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to upgrade websocket")
		return
	}
	defer conn.Close()

	s.logger.Info().Str("room", roomCode).Str("student", studentID).Msg("viewer connected")

	// Get room from manager
	room := s.screencastManager.GetRoom(roomCode)
	if room == nil {
		// Room exists in DB but not active in manager
		sendWSError(conn, "NOT_ACTIVE", "Stream not started yet")
		// Wait for status updates
		s.waitForRoomActive(conn, roomCode)
		return
	}

	// Check if stream is active
	if !room.IsActive() {
		sendWSError(conn, "NOT_ACTIVE", "Stream not started yet")
		s.waitForRoomActive(conn, roomCode)
		return
	}

	// Create peer connection for subscriber
	pc, err := webrtc.NewPeerConnection(s.screencastManager.GetWebRTCConfig())
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to create peer connection")
		sendWSError(conn, "PEER_ERROR", "Failed to create peer connection")
		return
	}
	defer pc.Close()

	// Add publisher track to this subscriber
	publisherTrack := room.GetPublisherTrack()
	if publisherTrack != nil {
		if _, err := pc.AddTrack(publisherTrack); err != nil {
			s.logger.Error().Err(err).Msg("failed to add track")
			sendWSError(conn, "TRACK_ERROR", "Failed to add stream")
			return
		}
	}

	// Register subscriber
	room.AddSubscriber(studentID, pc)
	defer room.RemoveSubscriber(studentID)

	// Handle ICE candidates
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		candidateJSON := c.ToJSON()
		msg, _ := screencast.NewCandidateMessage(candidateJSON)
		sendWSMessage(conn, msg)
	})

	// Handle connection state
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		s.logger.Info().Str("room", roomCode).Str("student", studentID).Str("state", state.String()).Msg("viewer connection state")
	})

	// Create offer for subscriber
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to create offer")
		sendWSError(conn, "SDP_ERROR", "Failed to create offer")
		return
	}

	if err := pc.SetLocalDescription(offer); err != nil {
		s.logger.Error().Err(err).Msg("failed to set local description")
		return
	}

	// Send offer to viewer
	offerMsg, _ := screencast.NewOfferMessage(offer.SDP)
	sendWSMessage(conn, offerMsg)

	// Process signaling messages
	for {
		_, rawMsg, err := conn.ReadMessage()
		if err != nil {
			s.logger.Debug().Err(err).Msg("viewer websocket read error")
			break
		}

		var msg screencast.SignalingMessage
		if err := json.Unmarshal(rawMsg, &msg); err != nil {
			s.logger.Warn().Err(err).Msg("invalid signaling message")
			continue
		}

		switch msg.Type {
		case screencast.MsgTypeAnswer:
			answer, err := msg.ParseAnswer()
			if err != nil {
				s.logger.Warn().Err(err).Msg("invalid answer")
				continue
			}

			if err := pc.SetRemoteDescription(webrtc.SessionDescription{
				Type: webrtc.SDPTypeAnswer,
				SDP:  answer.SDP,
			}); err != nil {
				s.logger.Error().Err(err).Msg("failed to set remote description")
			}

		case screencast.MsgTypeCandidate:
			candidate, err := msg.ParseCandidate()
			if err != nil {
				s.logger.Warn().Err(err).Msg("invalid candidate")
				continue
			}

			sdpMid := candidate.SDPMid
			sdpMLineIndex := candidate.SDPMLineIndex
			if err := pc.AddICECandidate(webrtc.ICECandidateInit{
				Candidate:     candidate.Candidate,
				SDPMid:        &sdpMid,
				SDPMLineIndex: &sdpMLineIndex,
			}); err != nil {
				s.logger.Warn().Err(err).Msg("failed to add ICE candidate")
			}
		}
	}

	s.logger.Info().Str("room", roomCode).Str("student", studentID).Msg("viewer disconnected")
}

// waitForRoomActive sends periodic status updates while waiting for room to become active.
func (s *classesService) waitForRoomActive(conn *websocket.Conn, roomCode string) {
	// Just keep connection alive with periodic status checks
	// Client should reconnect when ready
	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			return
		}

		room := s.screencastManager.GetRoom(roomCode)
		isActive := room != nil && room.IsActive()

		statusMsg, _ := screencast.NewStatusMessage(isActive, 0)
		if err := sendWSMessage(conn, statusMsg); err != nil {
			return
		}

		if isActive {
			// Room is now active, client should reconnect
			return
		}
	}
}

// GetScreencastStatus returns the status of a screencast room.
// GET /portal/api/screencast/{roomCode}
func (s *classesService) GetScreencastStatus(w http.ResponseWriter, r *http.Request) {
	roomCode := chi.URLParam(r, "roomCode")
	ctx := r.Context()

	dbRoom, err := s.store.GetScreencastRoomByCode(ctx, roomCode)
	if err != nil || dbRoom == nil {
		http.Error(w, "Room not found", http.StatusNotFound)
		return
	}

	// Check if active in manager
	room := s.screencastManager.GetRoom(roomCode)
	isActive := room != nil && room.IsActive()
	subscriberCount := 0
	if room != nil {
		subscriberCount = room.SubscriberCount()
	}

	// Build WebSocket URL
	wsProtocol := "wss"
	if strings.HasPrefix(s.config.PublicURL, "http://") {
		wsProtocol = "ws"
	}
	host := strings.TrimPrefix(strings.TrimPrefix(s.config.PublicURL, "https://"), "http://")
	wsURL := wsProtocol + "://" + host + "/ws/screencast/" + roomCode + "/view"

	response := map[string]interface{}{
		"roomCode":        roomCode,
		"distributionId":  dbRoom.DistributionID,
		"instructorId":    dbRoom.InstructorID,
		"isActive":        isActive,
		"subscriberCount": subscriberCount,
		"wsUrl":           wsURL,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// Helper functions

func sendWSMessage(conn *websocket.Conn, msg *screencast.SignalingMessage) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	return conn.WriteMessage(websocket.TextMessage, data)
}

func sendWSError(conn *websocket.Conn, code, message string) {
	msg, _ := screencast.NewErrorMessage(code, message)
	sendWSMessage(conn, msg)
}
