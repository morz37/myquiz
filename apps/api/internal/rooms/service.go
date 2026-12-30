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

// maxEmojis is the number of background emojis a player may choose.
const maxEmojis = 3

// SetEmojis validates and stores a participant's card background emojis,
// returning the normalized list actually persisted.
func (s *Service) SetEmojis(ctx context.Context, participantID, roomID string, emojis []string) ([]string, error) {
	clean, err := normalizeEmojis(emojis)
	if err != nil {
		return nil, err
	}
	if err := s.store.SetParticipantEmojis(ctx, participantID, roomID, clean); err != nil {
		return nil, err
	}
	return clean, nil
}

// normalizeEmojis trims, de-duplicates (order preserved) and validates the
// requested emojis, enforcing the maximum count.
func normalizeEmojis(in []string) ([]string, error) {
	out := make([]string, 0, maxEmojis)
	seen := map[string]bool{}
	for _, raw := range in {
		e := strings.TrimSpace(raw)
		if e == "" {
			continue
		}
		if !validEmoji(e) {
			return nil, invalid("emoji background contains an invalid emoji")
		}
		if seen[e] {
			continue
		}
		if len(out) >= maxEmojis {
			return nil, invalid("at most %d emojis are allowed", maxEmojis)
		}
		seen[e] = true
		out = append(out, e)
	}
	return out, nil
}

// validEmoji reports whether s is exactly one emoji glyph: a base emoji with an
// optional variation selector, skin-tone modifier and flag tag characters,
// optionally extended by ZWJ-joined base emojis, or a single regional-indicator
// pair (flag). Concatenated emojis, ASCII text and markup are all rejected, so
// the "up to 3 emojis" rule cannot be bypassed by packing glyphs into one entry.
func validEmoji(s string) bool {
	runes := []rune(s)
	if len(runes) == 0 || len(runes) > 16 {
		return false
	}
	i := 0
	consumeBase := func() bool {
		if i >= len(runes) || !isBaseEmoji(runes[i]) {
			return false
		}
		i++
		if i < len(runes) && (runes[i] == '\ufe0f' || runes[i] == '\ufe0e') {
			i++
		}
		if i < len(runes) && isSkinTone(runes[i]) {
			i++
		}
		for i < len(runes) && runes[i] >= 0xe0020 && runes[i] <= 0xe007f {
			i++
		}
		return true
	}

	if isRegional(runes[0]) {
		if len(runes) < 2 || !isRegional(runes[1]) {
			return false
		}
		i = 2
	} else if !consumeBase() {
		return false
	}

	for i < len(runes) {
		if runes[i] != '\u200d' {
			return false
		}
		i++
		if !consumeBase() {
			return false
		}
	}
	return true
}

// isBaseEmoji reports whether r can start an emoji glyph (excludes the regional
// indicators and skin-tone modifiers that only ever extend another glyph).
func isBaseEmoji(r rune) bool {
	if isRegional(r) || isSkinTone(r) {
		return false
	}
	return isEmojiRune(r)
}

// isRegional reports whether r is a regional-indicator symbol (flag letters).
func isRegional(r rune) bool { return r >= 0x1f1e6 && r <= 0x1f1ff }

// isSkinTone reports whether r is an emoji skin-tone modifier.
func isSkinTone(r rune) bool { return r >= 0x1f3fb && r <= 0x1f3ff }

// isEmojiRune covers the Unicode blocks that carry emoji, dingbats and the
// symbol characters commonly used as emoji.
func isEmojiRune(r rune) bool {
	switch {
	case r >= 0x1f000 && r <= 0x1faff:
		return true
	case r >= 0x2600 && r <= 0x27bf:
		return true
	case r >= 0x2190 && r <= 0x21ff:
		return true
	case r >= 0x2300 && r <= 0x23ff:
		return true
	case r >= 0x2460 && r <= 0x24ff:
		return true
	case r >= 0x2900 && r <= 0x297f:
		return true
	case r >= 0x2b00 && r <= 0x2bff:
		return true
	case r == 0x3030 || r == 0x303d || r == 0x3297 || r == 0x3299:
		return true
	}
	return false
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

// Join registers a participant in a room and issues a participant token. The
// optional emojis are the player's card background chosen on the entry screen.
func (s *Service) Join(ctx context.Context, code, nickname string, emojis []string) (Room, Participant, string, error) {
	nickname = strings.TrimSpace(nickname)
	switch {
	case nickname == "":
		return Room{}, Participant{}, "", invalid("nickname is required")
	case len([]rune(nickname)) > 24:
		return Room{}, Participant{}, "", invalid("nickname must be at most 24 characters")
	}

	clean, err := normalizeEmojis(emojis)
	if err != nil {
		return Room{}, Participant{}, "", err
	}

	room, err := s.store.GetRoomByCode(ctx, code)
	if err != nil {
		return Room{}, Participant{}, "", err
	}
	if room.Status == StatusFinished {
		return Room{}, Participant{}, "", ErrRoomFinished
	}

	participant, err := s.store.CreateParticipant(ctx, room.ID, nickname, clean)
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
