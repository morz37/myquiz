package rooms

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"myquiz/internal/auth"
)

// Sentinel errors returned by the rooms service.
var (
	ErrRoomNotFound = errors.New("room not found")
	ErrQuizNotFound = errors.New("quiz not found")
	ErrNotInGame    = errors.New("not in game")
	ErrRoomFinished = errors.New("room finished")
)

// ValidationError carries a human-readable validation failure.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

func invalid(format string, args ...any) *ValidationError {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}

// Service orchestrates room lifecycle and participant sessions.
type Service struct {
	store    *Store
	secret   []byte
	tokenTTL time.Duration
}

// NewService builds a rooms service.
func NewService(store *Store, secret []byte, tokenTTL time.Duration) *Service {
	return &Service{store: store, secret: secret, tokenTTL: tokenTTL}
}

// CreateRoom creates a lobby room for a quiz owned by the host.
func (s *Service) CreateRoom(ctx context.Context, hostID, quizID string) (Room, error) {
	if strings.TrimSpace(quizID) == "" {
		return Room{}, invalid("quiz_id is required")
	}
	return s.store.CreateRoom(ctx, hostID, quizID)
}

// ListByHost returns all rooms owned by the host.
func (s *Service) ListByHost(ctx context.Context, hostID string) ([]HostRoomSummary, error) {
	return s.store.ListByHost(ctx, hostID)
}

// DeleteAllByHost removes all of the host's rooms and returns how many were deleted.
func (s *Service) DeleteAllByHost(ctx context.Context, hostID string) (int64, error) {
	return s.store.DeleteByHost(ctx, hostID)
}

// RoomInfo returns the public room summary for a code.
func (s *Service) RoomInfo(ctx context.Context, code string) (RoomInfo, error) {
	return s.store.GetRoomInfo(ctx, code)
}

// Room loads a room by code.
func (s *Service) Room(ctx context.Context, code string) (Room, error) {
	return s.store.GetRoomByCode(ctx, code)
}

// SetAvatar stores a participant's avatar media object id.
func (s *Service) SetAvatar(ctx context.Context, participantID, avatarMediaID string) error {
	return s.store.SetParticipantAvatar(ctx, participantID, avatarMediaID)
}

// HostRoom returns a room and its participants for the owning host.
func (s *Service) HostRoom(ctx context.Context, hostID, code string) (HostRoom, error) {
	room, err := s.store.GetHostRoom(ctx, hostID, code)
	if err != nil {
		return HostRoom{}, err
	}
	participants, err := s.store.ListParticipants(ctx, room.ID)
	if err != nil {
		return HostRoom{}, err
	}
	return HostRoom{Room: room, Participants: participants}, nil
}

// Join registers a participant in a room and issues a participant token.
func (s *Service) Join(ctx context.Context, code, nickname string) (Room, Participant, string, error) {
	nickname = strings.TrimSpace(nickname)
	switch {
	case nickname == "":
		return Room{}, Participant{}, "", invalid("nickname is required")
	case len([]rune(nickname)) > 24:
		return Room{}, Participant{}, "", invalid("nickname must be at most 24 characters")
	}

	room, err := s.store.GetRoomByCode(ctx, code)
	if err != nil {
		return Room{}, Participant{}, "", err
	}
	if room.Status == StatusFinished {
		return Room{}, Participant{}, "", ErrRoomFinished
	}

	participant, err := s.store.CreateParticipant(ctx, room.ID, nickname)
	if err != nil {
		return Room{}, Participant{}, "", err
	}

	token, err := auth.IssueParticipantToken(participant.ID, room.ID, participant.Nickname, s.secret, s.tokenTTL)
	if err != nil {
		return Room{}, Participant{}, "", err
	}
	return room, participant, token, nil
}

// Authenticate validates a participant token against a room code.
func (s *Service) Authenticate(ctx context.Context, code, token string) (Room, Participant, error) {
	claims, err := auth.ParseParticipantToken(token, s.secret)
	if err != nil {
		return Room{}, Participant{}, ErrNotInGame
	}

	room, err := s.store.GetRoomByCode(ctx, code)
	if err != nil {
		if errors.Is(err, ErrRoomNotFound) {
			return Room{}, Participant{}, ErrNotInGame
		}
		return Room{}, Participant{}, err
	}
	if claims.RoomID != room.ID {
		return Room{}, Participant{}, ErrNotInGame
	}
	if room.Status == StatusFinished {
		return Room{}, Participant{}, ErrRoomFinished
	}

	participant, err := s.store.GetParticipant(ctx, claims.ParticipantID, room.ID)
	if err != nil {
		return Room{}, Participant{}, ErrNotInGame
	}
	return room, participant, nil
}
