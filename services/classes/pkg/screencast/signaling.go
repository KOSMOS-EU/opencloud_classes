package screencast

import (
	"encoding/json"

	"github.com/pion/webrtc/v3"
)

// MessageType identifies the type of signaling message.
type MessageType string

const (
	// Signaling messages
	MsgTypeOffer     MessageType = "offer"
	MsgTypeAnswer    MessageType = "answer"
	MsgTypeCandidate MessageType = "candidate"

	// Control messages
	MsgTypeJoin   MessageType = "join"
	MsgTypeLeave  MessageType = "leave"
	MsgTypeError  MessageType = "error"
	MsgTypeStatus MessageType = "status"
)

// SignalingMessage is the base message structure for WebSocket communication.
type SignalingMessage struct {
	Type    MessageType     `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// OfferPayload contains an SDP offer.
type OfferPayload struct {
	SDP string `json:"sdp"`
}

// AnswerPayload contains an SDP answer.
type AnswerPayload struct {
	SDP string `json:"sdp"`
}

// CandidatePayload contains an ICE candidate.
type CandidatePayload struct {
	Candidate        string `json:"candidate"`
	SDPMid           string `json:"sdpMid,omitempty"`
	SDPMLineIndex    uint16 `json:"sdpMLineIndex,omitempty"`
	UsernameFragment string `json:"usernameFragment,omitempty"`
}

// JoinPayload contains join request data.
type JoinPayload struct {
	RoomCode  string `json:"roomCode"`
	StudentID string `json:"studentId,omitempty"` // For viewers
	Role      string `json:"role"`                // "caster" or "viewer"
}

// StatusPayload contains room status information.
type StatusPayload struct {
	IsActive        bool `json:"isActive"`
	SubscriberCount int  `json:"subscriberCount"`
}

// ErrorPayload contains error information.
type ErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// NewOfferMessage creates an offer signaling message.
func NewOfferMessage(sdp string) (*SignalingMessage, error) {
	payload, err := json.Marshal(OfferPayload{SDP: sdp})
	if err != nil {
		return nil, err
	}
	return &SignalingMessage{Type: MsgTypeOffer, Payload: payload}, nil
}

// NewAnswerMessage creates an answer signaling message.
func NewAnswerMessage(sdp string) (*SignalingMessage, error) {
	payload, err := json.Marshal(AnswerPayload{SDP: sdp})
	if err != nil {
		return nil, err
	}
	return &SignalingMessage{Type: MsgTypeAnswer, Payload: payload}, nil
}

// NewCandidateMessage creates a candidate signaling message.
func NewCandidateMessage(candidate webrtc.ICECandidateInit) (*SignalingMessage, error) {
	cp := CandidatePayload{
		Candidate: candidate.Candidate,
	}
	if candidate.SDPMid != nil {
		cp.SDPMid = *candidate.SDPMid
	}
	if candidate.SDPMLineIndex != nil {
		cp.SDPMLineIndex = *candidate.SDPMLineIndex
	}
	if candidate.UsernameFragment != nil {
		cp.UsernameFragment = *candidate.UsernameFragment
	}
	payload, err := json.Marshal(cp)
	if err != nil {
		return nil, err
	}
	return &SignalingMessage{Type: MsgTypeCandidate, Payload: payload}, nil
}

// NewStatusMessage creates a status signaling message.
func NewStatusMessage(isActive bool, subscriberCount int) (*SignalingMessage, error) {
	payload, err := json.Marshal(StatusPayload{
		IsActive:        isActive,
		SubscriberCount: subscriberCount,
	})
	if err != nil {
		return nil, err
	}
	return &SignalingMessage{Type: MsgTypeStatus, Payload: payload}, nil
}

// NewErrorMessage creates an error signaling message.
func NewErrorMessage(code, message string) (*SignalingMessage, error) {
	payload, err := json.Marshal(ErrorPayload{
		Code:    code,
		Message: message,
	})
	if err != nil {
		return nil, err
	}
	return &SignalingMessage{Type: MsgTypeError, Payload: payload}, nil
}

// ParseOffer parses an offer payload from a signaling message.
func (m *SignalingMessage) ParseOffer() (*OfferPayload, error) {
	var p OfferPayload
	if err := json.Unmarshal(m.Payload, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// ParseAnswer parses an answer payload from a signaling message.
func (m *SignalingMessage) ParseAnswer() (*AnswerPayload, error) {
	var p AnswerPayload
	if err := json.Unmarshal(m.Payload, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// ParseCandidate parses a candidate payload from a signaling message.
func (m *SignalingMessage) ParseCandidate() (*CandidatePayload, error) {
	var p CandidatePayload
	if err := json.Unmarshal(m.Payload, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// ParseJoin parses a join payload from a signaling message.
func (m *SignalingMessage) ParseJoin() (*JoinPayload, error) {
	var p JoinPayload
	if err := json.Unmarshal(m.Payload, &p); err != nil {
		return nil, err
	}
	return &p, nil
}
