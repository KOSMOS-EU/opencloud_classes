package svc

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v3"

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

	// Verify admin session (WebSockets can't use headers, so we use cookie)
	session := s.getAdminSession(r)
	if session == nil {
		s.logger.Warn().Str("room", roomCode).Msg("screencast cast: no admin session")
		http.Error(w, "Not authenticated", http.StatusUnauthorized)
		return
	}

	s.logger.Info().Str("room", roomCode).Str("user", session.Email).Msg("screencast cast: admin authenticated")

	// Upgrade to WebSocket
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to upgrade websocket")
		return
	}
	defer conn.Close()

	// Wrap connection for thread-safe writes
	ws := newWSWriter(conn)

	s.logger.Info().Str("room", roomCode).Str("user", session.Email).Msg("caster connected")

	// Get or create room in manager
	room := s.screencastManager.GetRoom(roomCode)
	if room == nil {
		room = s.screencastManager.CreateRoom(roomCode, dbRoom.DistributionID, dbRoom.InstructorID)
	}

	// Create peer connection for publisher (using manager's API with configured settings)
	pc, err := s.screencastManager.NewPeerConnection()
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to create peer connection")
		ws.sendError("PEER_ERROR", "Failed to create peer connection")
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
		// Store the SSRC for PLI requests
		room.SetPublisherSSRC(uint32(remoteTrack.SSRC()))
		trackMu.Unlock()

		// Mark room as active
		s.store.UpdateScreencastRoomActive(ctx, roomCode, true)

		// Forward RTP packets
		buf := make([]byte, 1500)
		packetCount := 0
		for {
			n, _, err := remoteTrack.Read(buf)
			if err != nil {
				s.logger.Debug().Err(err).Msg("track read ended")
				break
			}

			packetCount++
			if packetCount%500 == 1 {
				s.logger.Info().
					Int("packet", packetCount).
					Int("bytes", n).
					Int("subscribers", room.SubscriberCount()).
					Msg("forwarding RTP packet")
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
		ws.sendMessage(msg)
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

			// Debug: Log offer details
			s.logger.Info().
				Str("offer_ice_ufrag", extractIceUfrag(offer.SDP)).
				Int("offer_sdp_len", len(offer.SDP)).
				Bool("has_video", strings.Contains(offer.SDP, "m=video")).
				Bool("has_audio", strings.Contains(offer.SDP, "m=audio")).
				Msg("received offer from caster")

			// Set remote description
			if err := pc.SetRemoteDescription(webrtc.SessionDescription{
				Type: webrtc.SDPTypeOffer,
				SDP:  offer.SDP,
			}); err != nil {
				s.logger.Error().Err(err).Msg("failed to set remote description")
				ws.sendError("SDP_ERROR", "Failed to set offer")
				continue
			}

			// Log transceiver details for debugging
			for i, tr := range pc.GetTransceivers() {
				s.logger.Info().
					Int("index", i).
					Str("direction", tr.Direction().String()).
					Str("kind", tr.Kind().String()).
					Str("mid", tr.Mid()).
					Msg("transceiver details")
			}

			// Create answer
			answer, err := pc.CreateAnswer(nil)
			if err != nil {
				s.logger.Error().Err(err).Msg("failed to create answer")
				ws.sendError("SDP_ERROR", "Failed to create answer")
				continue
			}

			if err := pc.SetLocalDescription(answer); err != nil {
				s.logger.Error().Err(err).Msg("failed to set local description")
				continue
			}

			// Send answer - use LocalDescription which has the complete SDP with ICE credentials
			localDesc := pc.LocalDescription()
			if localDesc == nil {
				s.logger.Error().Msg("local description is nil after setting")
				continue
			}

			// Debug: Log full SDP content to diagnose missing ice-ufrag
			s.logger.Info().
				Str("ice-ufrag", extractIceUfrag(localDesc.SDP)).
				Int("sdp_len", len(localDesc.SDP)).
				Msg("answer SDP ice-ufrag check")

			// Log the full SDP for debugging
			s.logger.Debug().Str("full_sdp", localDesc.SDP).Msg("full answer SDP")

			// Check if we got the ORIGINAL answer SDP instead (before SetLocalDescription modified it)
			s.logger.Info().
				Str("answer_ice_ufrag", extractIceUfrag(answer.SDP)).
				Int("answer_sdp_len", len(answer.SDP)).
				Msg("original answer SDP ice-ufrag check")

			// Use the ORIGINAL answer.SDP, not localDesc.SDP
			// LocalDescription may be modified by ICE gathering, but answer has the credentials
			answerSDP := answer.SDP
			if extractIceUfrag(answerSDP) == "not-found" {
				// If original answer also has no ice-ufrag, there's a bigger problem
				s.logger.Error().
					Str("answer_sdp_preview", answerSDP[:minInt(500, len(answerSDP))]).
					Msg("CRITICAL: answer SDP has no ice-ufrag!")
			}

			answerMsg, _ := screencast.NewAnswerMessage(answerSDP)
			ws.sendMessage(answerMsg)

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

	// Wrap connection for thread-safe writes
	ws := newWSWriter(conn)

	s.logger.Info().Str("room", roomCode).Str("student", studentID).Msg("viewer connected")

	// Get room from manager
	room := s.screencastManager.GetRoom(roomCode)
	if room == nil {
		// Room exists in DB but not active in manager
		ws.sendError("NOT_ACTIVE", "Stream not started yet")
		// Wait for status updates
		s.waitForRoomActive(conn, roomCode)
		return
	}

	// Check if stream is active
	if !room.IsActive() {
		ws.sendError("NOT_ACTIVE", "Stream not started yet")
		s.waitForRoomActive(conn, roomCode)
		return
	}

	// Create peer connection for subscriber (using manager's API with configured settings)
	pc, err := s.screencastManager.NewPeerConnection()
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to create peer connection")
		ws.sendError("PEER_ERROR", "Failed to create peer connection")
		return
	}
	defer pc.Close()

	// Add publisher track to this subscriber
	publisherTrack := room.GetPublisherTrack()
	if publisherTrack != nil {
		s.logger.Info().
			Str("room", roomCode).
			Str("student", studentID).
			Str("track_id", publisherTrack.ID()).
			Str("stream_id", publisherTrack.StreamID()).
			Str("codec", publisherTrack.Codec().MimeType).
			Msg("adding publisher track to subscriber")
		rtpSender, err := pc.AddTrack(publisherTrack)
		if err != nil {
			s.logger.Error().Err(err).Msg("failed to add track")
			ws.sendError("TRACK_ERROR", "Failed to add stream")
			return
		}
		s.logger.Info().Str("room", roomCode).Str("student", studentID).Msg("track added successfully")

		// Read RTCP from viewer and forward PLI to publisher
		go func() {
			rtcpBuf := make([]byte, 1500)
			for {
				n, _, err := rtpSender.Read(rtcpBuf)
				if err != nil {
					s.logger.Debug().Err(err).Str("student", studentID).Msg("RTCP read ended")
					return
				}

				// Forward any RTCP to publisher (PLI, FIR, NACK etc)
				if n > 0 {
					if err := room.ForwardRTCP(rtcpBuf[:n]); err != nil {
						s.logger.Debug().Err(err).Msg("failed to forward RTCP")
					}
				}
			}
		}()
	} else {
		s.logger.Warn().Str("room", roomCode).Str("student", studentID).Msg("no publisher track available!")
	}

	// Register subscriber
	room.AddSubscriber(studentID, pc)
	defer room.RemoveSubscriber(studentID)

	// Request a keyframe from publisher so new viewer can start decoding
	if err := room.RequestKeyframe(); err != nil {
		s.logger.Warn().Err(err).Msg("failed to request keyframe")
	}

	// Handle ICE candidates
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		candidateJSON := c.ToJSON()
		msg, _ := screencast.NewCandidateMessage(candidateJSON)
		ws.sendMessage(msg)
	})

	// Handle connection state
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		s.logger.Info().Str("room", roomCode).Str("student", studentID).Str("state", state.String()).Msg("viewer connection state")
	})

	// Create offer for subscriber
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to create offer")
		ws.sendError("SDP_ERROR", "Failed to create offer")
		return
	}

	if err := pc.SetLocalDescription(offer); err != nil {
		s.logger.Error().Err(err).Msg("failed to set local description")
		return
	}

	// Send offer to viewer
	offerMsg, _ := screencast.NewOfferMessage(offer.SDP)
	ws.sendMessage(offerMsg)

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

	// Get ICE servers config for client
	iceServersConfig := s.screencastManager.GetWebRTCConfig().ICEServers
	var iceServers []map[string]interface{}
	for _, server := range iceServersConfig {
		ice := map[string]interface{}{
			"urls": server.URLs,
		}
		if server.Username != "" {
			ice["username"] = server.Username
			ice["credential"] = server.Credential
			ice["credentialType"] = "password" // Required for long-term TURN credentials
		}
		iceServers = append(iceServers, ice)
	}

	response := map[string]interface{}{
		"roomCode":        roomCode,
		"distributionId":  dbRoom.DistributionID,
		"instructorId":    dbRoom.InstructorID,
		"isActive":        isActive,
		"subscriberCount": subscriberCount,
		"wsUrl":           wsURL,
		"iceServers":      iceServers,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// Helper functions

// wsWriter wraps a websocket connection with a mutex for thread-safe writes
type wsWriter struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

func newWSWriter(conn *websocket.Conn) *wsWriter {
	return &wsWriter{conn: conn}
}

func (w *wsWriter) sendMessage(msg *screencast.SignalingMessage) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.conn.WriteMessage(websocket.TextMessage, data)
}

func (w *wsWriter) sendError(code, message string) {
	msg, _ := screencast.NewErrorMessage(code, message)
	w.sendMessage(msg)
}

// Legacy functions for backward compatibility (used in waitForRoomActive)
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

// extractIceUfrag extracts the ice-ufrag from an SDP string for logging
func extractIceUfrag(sdp string) string {
	for _, line := range strings.Split(sdp, "\n") {
		if strings.HasPrefix(line, "a=ice-ufrag:") {
			return strings.TrimPrefix(line, "a=ice-ufrag:")
		}
	}
	return "not-found"
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
