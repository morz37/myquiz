package quizzes

import "time"

// Round answer modes.
const (
	AnswerVoice = "voice"
	AnswerText  = "text"
)

// Round question display modes.
const (
	DisplayText          = "text"
	DisplayCategoryValue = "category_value"
)

// Round types.
const (
	RoundSvoya  = "svoya"
	RoundChoice = "choice"
	RoundText   = "text"
)

// Media scopes for MediaURLs lookups.
const (
	MediaScopeQuestion = "question"
	MediaScopeCategory = "category"
	MediaScopeRound    = "round"
	MediaScopeQuiz     = "quiz"
)

// Quiz is a host-owned quiz.
type Quiz struct {
	ID                  string    `json:"id"`
	OwnerID             string    `json:"owner_id"`
	Title               string    `json:"title"`
	Description         string    `json:"description"`
	DefaultTimeLimitS   int32     `json:"default_time_limit_s"`
	AnswerTimeLimitS    int32     `json:"answer_time_limit_s"`
	DefaultPoints       int32     `json:"default_points"`
	ShowScores          bool      `json:"show_scores"`
	CorrectSoundMediaID *string   `json:"correct_sound_media_id"`
	WrongSoundMediaID   *string   `json:"wrong_sound_media_id"`
	CorrectSoundURL     *string   `json:"correct_sound_url"`
	WrongSoundURL       *string   `json:"wrong_sound_url"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
	QuestionCount       int64     `json:"question_count"`
}

// Round is a game round with its settings and categories (rows).
type Round struct {
	ID                 string     `json:"id"`
	QuizID             string     `json:"quiz_id"`
	Type               string     `json:"type"`
	Title              string     `json:"title"`
	HostComment        string     `json:"host_comment"`
	NegativeOnWrong    bool       `json:"negative_on_wrong"`
	AnswerMode         string     `json:"answer_mode"`
	FirstValue         int32      `json:"first_value"`
	ValueStep          int32      `json:"value_step"`
	ColumnCount        int32      `json:"column_count"`
	Values             []int32    `json:"values"`
	TimerEnabled       bool       `json:"timer_enabled"`
	QuestionDisplay    string     `json:"question_display"`
	HostPicksResponder bool       `json:"host_picks_responder"`
	Position           int32      `json:"position"`
	Categories         []Category `json:"categories"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// Category is a row of the board with one question per column value.
type Category struct {
	ID          string     `json:"id"`
	RoundID     string     `json:"round_id"`
	Title       string     `json:"title"`
	HostComment string     `json:"host_comment"`
	Position    int32      `json:"position"`
	Questions   []Question `json:"questions"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// Question is a single cell: a question, its answer and the column it belongs to.
// Media is referenced by the media object id; the URLs are resolved on read.
type Question struct {
	ID               string    `json:"id"`
	CategoryID       string    `json:"category_id"`
	ColumnIndex      int32     `json:"column_index"`
	QuestionText     string    `json:"question_text"`
	AnswerText       string    `json:"answer_text"`
	QuestionMediaID  *string   `json:"question_media_id"`
	AnswerMediaID    *string   `json:"answer_media_id"`
	QuestionMediaURL *string   `json:"question_media_url"`
	AnswerMediaURL   *string   `json:"answer_media_url"`
	Options          []Option  `json:"options"`
	Position         int32     `json:"position"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// Option is an answer option (multiple-choice rounds).
type Option struct {
	Text      string `json:"text"`
	IsCorrect bool   `json:"is_correct"`
}

// QuizDetail is a quiz with its rounds, categories and questions.
type QuizDetail struct {
	Quiz
	Rounds []Round `json:"rounds"`
}

// QuizInput is the payload for creating or updating a quiz.
type QuizInput struct {
	Title               string
	Description         string
	DefaultTimeLimitS   int32
	AnswerTimeLimitS    int32
	DefaultPoints       int32
	ShowScores          bool
	CorrectSoundMediaID *string
	WrongSoundMediaID   *string
}

// RoundInput is the payload for creating or updating a round.
type RoundInput struct {
	Type               string
	Title              string
	HostComment        string
	NegativeOnWrong    bool
	AnswerMode         string
	FirstValue         int32
	ValueStep          int32
	ColumnCount        int32
	TimerEnabled       bool
	QuestionDisplay    string
	HostPicksResponder bool
}

// CategoryInput is the payload for creating or updating a category.
type CategoryInput struct {
	Title       string
	HostComment string
}

// QuestionInput is the payload for creating or updating a question.
type QuestionInput struct {
	ColumnIndex     int32
	QuestionText    string
	AnswerText      string
	QuestionMediaID *string
	AnswerMediaID   *string
	Options         []OptionInput
}

// OptionInput is a single option in a question payload.
type OptionInput struct {
	Text      string
	IsCorrect bool
}
