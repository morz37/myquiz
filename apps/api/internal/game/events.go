package game

// EventState is the single websocket event carrying the full game state.
const EventState = "state"

// Question phases (server-controlled state machine).
const (
	PhaseWaiting          = "waiting"           // no question selected
	PhaseQuestionSelected = "question_selected" // selected, answer buttons locked
	PhasePlaying          = "playing"           // host started, buttons active
	PhaseAnswerLocked     = "answer_locked"     // first buzzer fixed, others locked
	PhaseAnswerRevealed   = "answer_revealed"   // correct answer shown
	PhaseRetry            = "retry"             // previous player wrong, new attempt
	PhaseCompleted        = "completed"         // question finished
)

// BoardCell is a cell on the board.
type BoardCell struct {
	QuestionID  string `json:"question_id"`
	Value       int32  `json:"value"`
	Answered    bool   `json:"answered"`
	HasQuestion bool   `json:"has_question"`
}

// BoardRow is a category (row) of the board.
type BoardRow struct {
	CategoryID string      `json:"category_id"`
	Title      string      `json:"title"`
	Cells      []BoardCell `json:"cells"`
}

// BoardRound is a round (values are the columns, categories are the rows).
type BoardRound struct {
	ID     string     `json:"id"`
	Title  string     `json:"title"`
	Values []int32    `json:"values"`
	Rows   []BoardRow `json:"rows"`
}

// QuestionOption is an answer option for choice rounds (no correctness flag).
type QuestionOption struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
}

// CurrentQuestion is the currently selected cell.
type CurrentQuestion struct {
	QuestionID       string           `json:"question_id"`
	Type             string           `json:"type"`
	CategoryTitle    string           `json:"category_title"`
	RoundTitle       string           `json:"round_title"`
	Value            int32            `json:"value"`
	Display          string           `json:"display"`
	QuestionText     string           `json:"question_text"`
	QuestionMediaURL *string          `json:"question_media_url"`
	AnswerText       string           `json:"answer_text"`
	AnswerMediaURL   *string          `json:"answer_media_url"`
	Options          []QuestionOption `json:"options"`
	TimeLimitS       int32            `json:"time_limit_s"`
	Deadline         int64            `json:"deadline"`
	AnswerTimeLimitS int32            `json:"answer_time_limit_s"`
	AnswerDeadline   int64            `json:"answer_deadline"`
	QuestionHidden   bool             `json:"question_hidden"`
	Revealed         bool             `json:"revealed"`
	NegativeOnWrong  bool             `json:"negative_on_wrong"`
	AnswerMode       string           `json:"answer_mode"`
	HostComment      string           `json:"host_comment"`
}

// ScoreEntry is a participant's score.
type ScoreEntry struct {
	ParticipantID string  `json:"participant_id"`
	Nickname      string  `json:"nickname"`
	Score         int32   `json:"score"`
	AvatarURL     *string `json:"avatar_url"`
	// Emojis is the player's card background (0..3 Unicode emojis); an empty
	// slice means the default card.
	Emojis []string `json:"emoji_bg"`
}

// BuzzEntry is a participant who pressed the answer button this attempt.
type BuzzEntry struct {
	ParticipantID string `json:"participant_id"`
	Nickname      string `json:"nickname"`
	ReactionMs    int64  `json:"reaction_ms"`
}

// AttemptEntry is a finished attempt on the current question.
type AttemptEntry struct {
	ParticipantID string `json:"participant_id"`
	Nickname      string `json:"nickname"`
	ReactionMs    int64  `json:"reaction_ms"`
	Correct       bool   `json:"correct"`
}

// State is the full game state broadcast to all clients.
type State struct {
	Type          string           `json:"type"`
	Status        string           `json:"status"`
	QuizTitle     string           `json:"quiz_title"`
	ShowScores    bool             `json:"show_scores"`
	Theme         string           `json:"theme"`
	RoundType     string           `json:"round_type"`
	RoundIndex    int              `json:"round_index"`
	RoundCount    int              `json:"round_count"`
	QuestionIndex int              `json:"question_index"`
	QuestionTotal int              `json:"question_total"`
	Board         []BoardRound     `json:"board"`
	Current       *CurrentQuestion `json:"current"`
	Scores        []ScoreEntry     `json:"scores"`
	Phase         string           `json:"phase"`
	Paused        bool             `json:"paused"`
	BuzzOpen      bool             `json:"buzz_open"`
	Buzzed        []BuzzEntry      `json:"buzzed"`
	// LateBuzz is the first press received after the question timer expired;
	// the host decides whether that player may answer.
	LateBuzz       *BuzzEntry        `json:"late_buzz"`
	LateDenied     []string          `json:"late_denied"`
	ReplayTick     int               `json:"replay_tick"`
	WrongPlayers   []string          `json:"wrong_players"`
	AttemptLog     []AttemptEntry    `json:"attempt_log"`
	CorrectOptions []int             `json:"correct_options"`
	LastResult     string            `json:"last_result"`
	Answers        map[string]string `json:"answers"`
	// CorrectSoundURL/WrongSoundURL are the quiz's answer sounds, played on the
	// shared screen when the host marks an answer correct or wrong.
	CorrectSoundURL *string `json:"correct_sound_url"`
	WrongSoundURL   *string `json:"wrong_sound_url"`
	// AdminCorrectOptions is sent only to host clients (correct choice indices).
	AdminCorrectOptions []int `json:"admin_correct_options"`
}
