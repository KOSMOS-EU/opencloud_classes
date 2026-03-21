// Package screencast provides WebRTC-based screen sharing functionality.
// It uses Pion WebRTC for the SFU (Selective Forwarding Unit) implementation.
package screencast

import (
	"crypto/rand"
	"sync"

	"github.com/pion/webrtc/v3"
	"github.com/rs/zerolog"
)

// Config holds the configuration for the screencast service.
type Config struct {
	// ICEServers is a list of STUN/TURN servers for NAT traversal.
	ICEServers []webrtc.ICEServer

	// UDPPortMin is the minimum UDP port for WebRTC media.
	UDPPortMin uint16

	// UDPPortMax is the maximum UDP port for WebRTC media.
	UDPPortMax uint16

	// PublicIP is the public IP to advertise for ICE candidates.
	// If empty, Pion will auto-detect.
	PublicIP string
}

// Manager handles WebRTC rooms and peer connections.
type Manager struct {
	config    *Config
	webrtcAPI *webrtc.API
	rooms     map[string]*Room
	mu        sync.RWMutex
	logger    zerolog.Logger
}

// Room represents an active screencast session.
type Room struct {
	Code           string
	DistributionID string
	InstructorID   string

	// Publisher is the teacher's peer connection (screen source)
	publisher *webrtc.PeerConnection
	// publisherTrack is the video track from the teacher
	publisherTrack *webrtc.TrackLocalStaticRTP

	// Subscribers are student peer connections (viewers)
	subscribers map[string]*webrtc.PeerConnection

	mu     sync.RWMutex
	logger zerolog.Logger
}

// NewManager creates a new screencast manager.
func NewManager(config *Config, logger zerolog.Logger) *Manager {
	if config == nil {
		config = &Config{}
	}

	// Default STUN server if none provided
	if len(config.ICEServers) == 0 {
		config.ICEServers = []webrtc.ICEServer{
			{URLs: []string{"stun:stun.l.google.com:19302"}},
		}
	}

	// Default port range if not configured
	if config.UDPPortMin == 0 {
		config.UDPPortMin = 10000
	}
	if config.UDPPortMax == 0 {
		config.UDPPortMax = 20000
	}

	// Create SettingEngine with port range
	settingEngine := webrtc.SettingEngine{}
	settingEngine.SetEphemeralUDPPortRange(config.UDPPortMin, config.UDPPortMax)

	// Set NAT 1:1 IP mapping if public IP is configured
	if config.PublicIP != "" {
		settingEngine.SetNAT1To1IPs([]string{config.PublicIP}, webrtc.ICECandidateTypeHost)
	}

	// Create WebRTC API with custom settings
	webrtcAPI := webrtc.NewAPI(webrtc.WithSettingEngine(settingEngine))

	l := logger.With().Str("component", "screencast").Logger()
	l.Info().
		Uint16("udp_port_min", config.UDPPortMin).
		Uint16("udp_port_max", config.UDPPortMax).
		Str("public_ip", config.PublicIP).
		Int("ice_servers", len(config.ICEServers)).
		Msg("screencast manager initialized")

	return &Manager{
		config:    config,
		webrtcAPI: webrtcAPI,
		rooms:     make(map[string]*Room),
		logger:    l,
	}
}

// CreateRoom creates a new screencast room.
func (m *Manager) CreateRoom(roomCode, distributionID, instructorID string) *Room {
	m.mu.Lock()
	defer m.mu.Unlock()

	room := &Room{
		Code:           roomCode,
		DistributionID: distributionID,
		InstructorID:   instructorID,
		subscribers:    make(map[string]*webrtc.PeerConnection),
		logger:         m.logger.With().Str("room", roomCode).Logger(),
	}

	m.rooms[roomCode] = room
	m.logger.Info().Str("room", roomCode).Msg("screencast room created")

	return room
}

// GetRoom retrieves a room by code.
func (m *Manager) GetRoom(roomCode string) *Room {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.rooms[roomCode]
}

// DeleteRoom removes a room and closes all connections.
func (m *Manager) DeleteRoom(roomCode string) {
	m.mu.Lock()
	room, exists := m.rooms[roomCode]
	if exists {
		delete(m.rooms, roomCode)
	}
	m.mu.Unlock()

	if room != nil {
		room.Close()
	}
}

// GetWebRTCConfig returns the WebRTC configuration for peer connections.
func (m *Manager) GetWebRTCConfig() webrtc.Configuration {
	return webrtc.Configuration{
		ICEServers: m.config.ICEServers,
	}
}

// NewPeerConnection creates a new peer connection with the configured port range.
func (m *Manager) NewPeerConnection() (*webrtc.PeerConnection, error) {
	return m.webrtcAPI.NewPeerConnection(m.GetWebRTCConfig())
}

// Close shuts down the manager and all rooms.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for code, room := range m.rooms {
		room.Close()
		delete(m.rooms, code)
	}
}

// SetPublisher sets the publisher (teacher) for the room.
func (r *Room) SetPublisher(pc *webrtc.PeerConnection, track *webrtc.TrackLocalStaticRTP) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Close existing publisher if any
	if r.publisher != nil {
		r.publisher.Close()
	}

	r.publisher = pc
	r.publisherTrack = track
	r.logger.Info().Msg("publisher connected")
}

// AddSubscriber adds a viewer to the room.
func (r *Room) AddSubscriber(studentID string, pc *webrtc.PeerConnection) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Close existing connection for this student if any
	if existing, ok := r.subscribers[studentID]; ok {
		existing.Close()
	}

	r.subscribers[studentID] = pc
	r.logger.Info().Str("student", studentID).Msg("subscriber added")

	return nil
}

// RemoveSubscriber removes a viewer from the room.
func (r *Room) RemoveSubscriber(studentID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if pc, ok := r.subscribers[studentID]; ok {
		pc.Close()
		delete(r.subscribers, studentID)
		r.logger.Info().Str("student", studentID).Msg("subscriber removed")
	}
}

// GetPublisherTrack returns the publisher's video track.
func (r *Room) GetPublisherTrack() *webrtc.TrackLocalStaticRTP {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.publisherTrack
}

// IsActive returns true if a publisher is connected.
func (r *Room) IsActive() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.publisher != nil && r.publisherTrack != nil
}

// SubscriberCount returns the number of active subscribers.
func (r *Room) SubscriberCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.subscribers)
}

// Close closes all connections in the room.
func (r *Room) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.publisher != nil {
		r.publisher.Close()
		r.publisher = nil
		r.publisherTrack = nil
	}

	for id, pc := range r.subscribers {
		pc.Close()
		delete(r.subscribers, id)
	}

	r.logger.Info().Msg("room closed")
}

// GenerateRoomCode generates a 6-character room code.
func GenerateRoomCode() string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // Avoid confusing chars (0/O, 1/I/L)
	code := make([]byte, 6)
	rand.Read(code)
	for i := range code {
		code[i] = chars[code[i]%byte(len(chars))]
	}
	return string(code)
}
