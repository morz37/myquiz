package rooms

import "time"

// Room statuses.
const (
	StatusLobby    = "lobby"
	StatusPlaying  = "playing"
	StatusFinished = "finished"
)

// Room is a live quiz session owned by a host and backed by a quiz.
type Room struct {
	ID                   string     `json:"id"`
	Code                 string     `json:"code"`
	QuizID               string     `json:"quiz_id"`
	HostID               string     `json:"host_id"`
	Status               string     `json:"status"`
	RoundIndex           int32      `json:"round_index"`
	CurrentQuestionIndex int32      `json:"current_question_index"`
	CreatedAt            time.Time  `json:"created_at"`
	StartedAt            *time.Time `json:"started_at"`
	EndedAt              *time.Time `json:"ended_at"`
}

// Participant is a player inside a single room. The avatar is referenced by its
// media object id; the URL is resolved on read.
type Participant struct {
	ID            string  `json:"id"`
	RoomID        string  `json:"room_id"`
	Nickname      string  `json:"nickname"`
	Score         int32   `json:"score"`
	AvatarMediaID *string `json:"avatar_media_id"`
	AvatarURL     *string `json:"avatar_url"`
	// Emojis is the player's chosen card background (0..3 Unicode emojis).
	Emojis     []string  `json:"emoji_bg"`
	JoinedAt   time.Time `json:"joined_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
}

// RoomInfo is the public summary shown on the participant join page.
type RoomInfo struct {
	Code             string `json:"code"`
	Status           string `json:"status"`
	QuizTitle        string `json:"quiz_title"`
	QuestionCount    int64  `json:"question_count"`
	ParticipantCount int64  `json:"participant_count"`
}

// HostRoom is the host view of a room with its participants.
type HostRoom struct {
	Room         Room          `json:"room"`
	Participants []Participant `json:"participants"`
}

// HostRoomSummary is one of a host's rooms in their history list.
type HostRoomSummary struct {
	ID               string    `json:"id"`
	Code             string    `json:"code"`
	QuizTitle        string    `json:"quiz_title"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	ParticipantCount int64     `json:"participant_count"`
}
