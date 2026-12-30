package game

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"myquiz/internal/quizzes"
	"myquiz/internal/rooms"
)

// Identity describes a connected client.
type Identity struct {
	ParticipantID string
	Nickname      string
	IsHost        bool
}

// Hub tracks live rooms.
type Hub struct {
	mu    sync.Mutex
	rooms map[string]*Room

	log          *slog.Logger
	roomsStore   *rooms.Store
	quizzesStore *quizzes.Store
	allowAnyWS   bool
}

// NewHub builds a realtime hub. allowAnyWS relaxes the websocket Origin check (dev).
func NewHub(roomsStore *rooms.Store, quizzesStore *quizzes.Store, log *slog.Logger, allowAnyWS bool) *Hub {
	return &Hub{
		rooms:        map[string]*Room{},
		log:          log,
		roomsStore:   roomsStore,
		quizzesStore: quizzesStore,
		allowAnyWS:   allowAnyWS,
	}
}

// LogError logs a websocket-related error.
func (h *Hub) LogError(msg string, err error) {
	h.log.Error(msg, "err", err)
}

func (h *Hub) dbCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func (h *Hub) getOrCreate(ctx context.Context, room rooms.Room) (*Room, error) {
	h.mu.Lock()
	r, ok := h.rooms[room.ID]
	if !ok {
		r = &Room{
			hub:          h,
			id:           room.ID,
			code:         room.Code,
			quizID:       room.QuizID,
			status:       room.Status,
			roundIndex:   int(room.RoundIndex),
			phase:        PhaseWaiting,
			answered:     map[string]bool{},
			wrongPlayers: map[string]bool{},
			answers:      map[string]string{},
			clients:      map[*Client]struct{}{},
		}
		h.rooms[room.ID] = r
	}
	h.mu.Unlock()

	if err := r.ensureLoaded(ctx); err != nil {
		return nil, err
	}
	return r, nil
}

// Start sets the room to playing.
func (h *Hub) Start(ctx context.Context, room rooms.Room) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	return r.start()
}

// Select opens a board cell.
func (h *Hub) Select(ctx context.Context, room rooms.Room, questionID string) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	return r.selectQuestion(questionID)
}

// Show starts the question (activates answer buttons and timing).
func (h *Hub) Show(ctx context.Context, room rooms.Room) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	r.showQuestion()
	return nil
}

// Skip finishes the current question without scoring.
func (h *Hub) Skip(ctx context.Context, room rooms.Room) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	r.skipQuestion()
	return nil
}

// Reveal shows the correct answer without scoring.
func (h *Hub) Reveal(ctx context.Context, room rooms.Room) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	r.revealAnswer()
	return nil
}

// Correct awards points to the current responder and finishes the question.
func (h *Hub) Correct(ctx context.Context, room rooms.Room) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	r.markCorrect()
	return nil
}

// Wrong marks the responder wrong and opens a new attempt.
func (h *Hub) Wrong(ctx context.Context, room rooms.Room) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	r.markWrong()
	return nil
}

// Stop pauses the round (no new buzzes).
func (h *Hub) Stop(ctx context.Context, room rooms.Room) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	r.stop()
	return nil
}

// Resume continues a paused round.
func (h *Hub) Resume(ctx context.Context, room rooms.Room) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	r.resume()
	return nil
}

// AcceptLateBuzz lets the player who pressed after the timer answer the question.
func (h *Hub) AcceptLateBuzz(ctx context.Context, room rooms.Room) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	r.acceptLateBuzz()
	return nil
}

// DenyLateBuzz dismisses the late press request.
func (h *Hub) DenyLateBuzz(ctx context.Context, room rooms.Room) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	r.denyLateBuzz()
	return nil
}

// ReplayQuestion restarts the question timer and the question media playback.
func (h *Hub) ReplayQuestion(ctx context.Context, room rooms.Room) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	r.replayQuestion()
	return nil
}

// SetRound switches the active round.
func (h *Hub) SetRound(ctx context.Context, room rooms.Room, index int) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	r.setRound(index)
	return nil
}

// SetTheme sets the client theme broadcast to the room (host-controlled).
func (h *Hub) SetTheme(ctx context.Context, room rooms.Room, theme string) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	r.setTheme(theme)
	return nil
}

// SetScore sets a participant's score to an absolute value and broadcasts the
// updated scores (host correction during a game).
func (h *Hub) SetScore(ctx context.Context, room rooms.Room, participantID string, score int32) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	dbctx, cancel := h.dbCtx()
	defer cancel()
	if err := h.roomsStore.SetScore(dbctx, participantID, r.id, score); err != nil {
		return err
	}
	r.broadcast(context.Background())
	return nil
}

// End finishes the room.
func (h *Hub) End(ctx context.Context, room rooms.Room) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	r.finish()
	return nil
}

// Complete finishes the current question (reveal + auto-score for choice/text).
func (h *Hub) Complete(ctx context.Context, room rooms.Room) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	r.completeQuestion()
	return nil
}

// Close hides the current question (finishes it on the board).
func (h *Hub) Close(ctx context.Context, room rooms.Room) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	r.hideCurrent()
	return nil
}

// Notify broadcasts the current room state to all connected clients.
func (h *Hub) Notify(ctx context.Context, room rooms.Room) error {
	r, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}
	r.broadcast(context.Background())
	return nil
}

// Serve upgrades an HTTP request to a websocket and streams state.
func (h *Hub) Serve(ctx context.Context, w http.ResponseWriter, req *http.Request, room rooms.Room, id Identity) error {
	roomState, err := h.getOrCreate(ctx, room)
	if err != nil {
		return err
	}

	conn, err := websocket.Accept(w, req, &websocket.AcceptOptions{
		InsecureSkipVerify: h.allowAnyWS,
		OriginPatterns: []string{
			"localhost:3000", "localhost:8080",
			"127.0.0.1:3000", "127.0.0.1:8080",
		},
	})
	if err != nil {
		return err
	}
	conn.SetReadLimit(4096)

	client := &Client{
		room:          roomState,
		participantID: id.ParticipantID,
		nickname:      id.Nickname,
		isHost:        id.IsHost,
		send:          make(chan []byte, 32),
	}
	roomState.addClient(client)
	defer roomState.removeClient(client)
	defer conn.CloseNow()

	wsctx := req.Context()

	client.trySend(mustJSON(roomState.state(ctx, id.IsHost)))

	go client.writeLoop(wsctx, conn)
	client.readLoop(wsctx, conn)
	return nil
}

// Room is the live state of a SuedGame room.
type Room struct {
	hub    *Hub
	id     string
	code   string
	quizID string

	mu          sync.Mutex
	status      string
	quizTitle   string
	defaultTime int32
	answerTime  int32
	showScores  bool
	theme       string
	// correctSoundURL/wrongSoundURL are the quiz's answer buttons sounds, played
	// on the shared screen when the host marks an answer correct or wrong.
	correctSoundURL *string
	wrongSoundURL   *string
	rounds          []quizzes.Round
	loaded          bool
	roundIndex      int
	answered        map[string]bool
	current         *current

	phase        string
	paused       bool
	attemptStart int64
	buzzed       []BuzzEntry
	lateBuzz     *BuzzEntry
	lateDenied   map[string]bool
	replayTick   int
	wrongPlayers map[string]bool
	attemptLog   []AttemptEntry

	qIndex      int
	answers     map[string]string
	timer       *time.Timer
	remainingMs int64

	answerTimer    *time.Timer
	answerDeadline int64

	lastResult string

	clients map[*Client]struct{}
}

type current struct {
	q              quizzes.Question
	categoryTitle  string
	round          quizzes.Round
	value          int32
	questionHidden bool
	revealed       bool
	deadline       int64
}

func (r *Room) ensureLoaded(ctx context.Context) error {
	r.mu.Lock()
	if r.loaded {
		r.mu.Unlock()
		return nil
	}
	r.mu.Unlock()

	rounds, err := r.hub.quizzesStore.BoardByQuiz(ctx, r.quizID)
	if err != nil {
		return err
	}
	title, defaultTime, answerTime, showScores, correctSound, wrongSound, err := r.hub.quizzesStore.QuizMeta(ctx, r.quizID)
	if err != nil {
		return err
	}

	r.mu.Lock()
	r.rounds = rounds
	r.quizTitle = title
	r.defaultTime = defaultTime
	r.answerTime = answerTime
	r.showScores = showScores
	r.correctSoundURL = correctSound
	r.wrongSoundURL = wrongSound
	r.loaded = true
	r.mu.Unlock()
	return nil
}

func (r *Room) addClient(c *Client) {
	r.mu.Lock()
	r.clients[c] = struct{}{}
	r.mu.Unlock()
}

func (r *Room) removeClient(c *Client) {
	r.mu.Lock()
	delete(r.clients, c)
	r.mu.Unlock()
}

func (r *Room) broadcast(ctx context.Context) {
	hostData := mustJSON(r.state(ctx, true))
	partData := mustJSON(r.state(ctx, false))
	r.mu.Lock()
	clients := make([]*Client, 0, len(r.clients))
	for c := range r.clients {
		clients = append(clients, c)
	}
	r.mu.Unlock()
	for _, c := range clients {
		if c.isHost {
			c.trySend(hostData)
		} else {
			c.trySend(partData)
		}
	}
}

func (r *Room) buzzOpenLocked() bool {
	if r.paused || r.current == nil {
		return false
	}
	return r.phase == PhasePlaying || r.phase == PhaseRetry
}

// resetLateLocked clears the "pressed after the timer" request for the current question.
func (r *Room) resetLateLocked() {
	r.lateBuzz = nil
	r.lateDenied = map[string]bool{}
}

func (r *Room) state(ctx context.Context, host bool) State {
	r.mu.Lock()
	board := make([]BoardRound, 0, len(r.rounds))
	for _, rd := range r.rounds {
		values := rd.Values
		rows := make([]BoardRow, 0, len(rd.Categories))
		for _, c := range rd.Categories {
			byCol := map[int32]quizzes.Question{}
			for _, q := range c.Questions {
				byCol[q.ColumnIndex] = q
			}
			cells := make([]BoardCell, 0, len(values))
			for ci := range values {
				if q, ok := byCol[int32(ci)]; ok {
					cells = append(cells, BoardCell{QuestionID: q.ID, Value: values[ci], Answered: r.answered[q.ID], HasQuestion: true})
				} else {
					cells = append(cells, BoardCell{Value: values[ci], HasQuestion: false})
				}
			}
			rows = append(rows, BoardRow{CategoryID: c.ID, Title: c.Title, Cells: cells})
		}
		board = append(board, BoardRound{ID: rd.ID, Title: rd.Title, Values: values, Rows: rows})
	}

	var cur *CurrentQuestion
	correctOptions := []int{}
	if r.current != nil {
		opts := make([]QuestionOption, 0, len(r.current.q.Options))
		for i, o := range r.current.q.Options {
			opts = append(opts, QuestionOption{Index: i, Text: o.Text})
		}
		cur = &CurrentQuestion{
			QuestionID:       r.current.q.ID,
			Type:             r.current.round.Type,
			CategoryTitle:    r.current.categoryTitle,
			RoundTitle:       r.current.round.Title,
			Value:            r.current.value,
			Display:          r.current.round.QuestionDisplay,
			QuestionText:     r.current.q.QuestionText,
			QuestionMediaURL: r.current.q.QuestionMediaURL,
			AnswerText:       r.current.q.AnswerText,
			AnswerMediaURL:   r.current.q.AnswerMediaURL,
			Options:          opts,
			TimeLimitS:       r.defaultTime,
			Deadline:         r.current.deadline,
			AnswerTimeLimitS: r.answerTime,
			AnswerDeadline:   r.answerDeadline,
			QuestionHidden:   r.current.questionHidden,
			Revealed:         r.current.revealed,
			NegativeOnWrong:  r.current.round.NegativeOnWrong,
			AnswerMode:       r.current.round.AnswerMode,
			HostComment:      r.current.round.HostComment,
		}
		if r.current.revealed {
			for i, o := range r.current.q.Options {
				if o.IsCorrect {
					correctOptions = append(correctOptions, i)
				}
			}
		}
	}

	roundType := ""
	questionTotal := 0
	if r.roundIndex < len(r.rounds) {
		roundType = r.rounds[r.roundIndex].Type
		questionTotal = len(roundQuestions(r.rounds[r.roundIndex]))
	}

	adminCorrect := []int{}
	if host && r.current != nil {
		for i, o := range r.current.q.Options {
			if o.IsCorrect {
				adminCorrect = append(adminCorrect, i)
			}
		}
	}

	wrong := make([]string, 0, len(r.wrongPlayers))
	for pid := range r.wrongPlayers {
		wrong = append(wrong, pid)
	}

	lateDenied := make([]string, 0, len(r.lateDenied))
	for pid := range r.lateDenied {
		lateDenied = append(lateDenied, pid)
	}

	st := State{
		Type:           EventState,
		Status:         r.status,
		QuizTitle:      r.quizTitle,
		ShowScores:     r.showScores,
		Theme:          r.theme,
		RoundType:      roundType,
		RoundIndex:     r.roundIndex,
		RoundCount:     len(r.rounds),
		QuestionIndex:  r.qIndex,
		QuestionTotal:  questionTotal,
		Board:          board,
		Current:        cur,
		Phase:          r.phase,
		Paused:         r.paused,
		BuzzOpen:       r.buzzOpenLocked(),
		LateBuzz:       copyBuzzEntry(r.lateBuzz),
		LateDenied:     lateDenied,
		ReplayTick:     r.replayTick,
		Buzzed:         append([]BuzzEntry{}, r.buzzed...),
		WrongPlayers:   wrong,
		AttemptLog:     append([]AttemptEntry{}, r.attemptLog...),
		CorrectOptions: correctOptions,
		LastResult:     r.lastResult,
		Answers:        copyAnswers(r.answers),

		CorrectSoundURL: r.correctSoundURL,
		WrongSoundURL:   r.wrongSoundURL,

		AdminCorrectOptions: adminCorrect,
	}
	r.mu.Unlock()

	dbctx, cancel := r.hub.dbCtx()
	if participants, err := r.hub.roomsStore.ListParticipants(dbctx, r.id); err == nil {
		scores := make([]ScoreEntry, 0, len(participants))
		for _, p := range participants {
			emojis := p.Emojis
			if emojis == nil {
				emojis = []string{}
			}
			scores = append(scores, ScoreEntry{ParticipantID: p.ID, Nickname: p.Nickname, Score: p.Score, AvatarURL: p.AvatarURL, Emojis: emojis})
		}
		st.Scores = scores
	}
	cancel()
	return st
}

func (r *Room) start() error {
	r.mu.Lock()
	if r.status != rooms.StatusLobby {
		r.mu.Unlock()
		return nil
	}
	r.status = rooms.StatusPlaying
	r.phase = PhaseWaiting
	r.mu.Unlock()

	dbctx, cancel := r.hub.dbCtx()
	defer cancel()
	if err := r.hub.roomsStore.Start(dbctx, r.id); err != nil {
		r.hub.log.Error("start room", "err", err)
	}
	r.broadcast(context.Background())
	return nil
}

func (r *Room) findQuestion(questionID string) (quizzes.Question, string, quizzes.Round, bool) {
	for _, rd := range r.rounds {
		for _, c := range rd.Categories {
			for _, q := range c.Questions {
				if q.ID == questionID {
					return q, c.Title, rd, true
				}
			}
		}
	}
	return quizzes.Question{}, "", quizzes.Round{}, false
}

func (r *Room) selectQuestion(questionID string) error {
	r.mu.Lock()
	if r.status != rooms.StatusPlaying {
		r.mu.Unlock()
		return nil
	}
	q, categoryTitle, round, ok := r.findQuestion(questionID)
	if !ok || round.Type != quizzes.RoundSvoya {
		r.mu.Unlock()
		return nil
	}
	r.current = &current{
		q:              q,
		categoryTitle:  categoryTitle,
		round:          round,
		value:          round.FirstValue + q.ColumnIndex*round.ValueStep,
		questionHidden: true,
		revealed:       false,
	}
	r.phase = PhaseQuestionSelected
	r.paused = false
	r.buzzed = nil
	r.resetLateLocked()
	r.wrongPlayers = map[string]bool{}
	r.attemptLog = nil
	r.lastResult = ""
	r.stopTimerLocked()
	r.mu.Unlock()

	r.broadcast(context.Background())
	return nil
}

func roundQuestions(rd quizzes.Round) []quizzes.Question {
	out := []quizzes.Question{}
	for _, c := range rd.Categories {
		out = append(out, c.Questions...)
	}
	return out
}

func (r *Room) stopTimerLocked() {
	if r.timer != nil {
		r.timer.Stop()
		r.timer = nil
	}
	if r.answerTimer != nil {
		r.answerTimer.Stop()
		r.answerTimer = nil
	}
	r.answerDeadline = 0
}

func (r *Room) timerFullMsLocked() int64 {
	if r.current == nil || !r.current.round.TimerEnabled || r.defaultTime <= 0 {
		return 0
	}
	return int64(r.defaultTime) * 1000
}

// armTimerLocked starts the countdown for ms milliseconds (ms<=0 stops it).
func (r *Room) armTimerLocked(ms int64) {
	r.stopTimerLocked()
	if r.current == nil {
		return
	}
	if ms <= 0 {
		r.current.deadline = 0
		return
	}
	after := time.Duration(ms) * time.Millisecond
	r.current.deadline = time.Now().Add(after).UnixMilli()
	r.timer = time.AfterFunc(after, r.timerExpired)
}

// timerExpired pauses the round when time runs out; the host decides what's next.
func (r *Room) timerExpired() {
	r.mu.Lock()
	if r.phase != PhasePlaying {
		r.mu.Unlock()
		return
	}
	r.timer = nil
	r.paused = true
	r.remainingMs = 0
	if r.current != nil {
		r.current.deadline = 0
	}
	r.mu.Unlock()
	r.broadcast(context.Background())
}

// answerTimeout fires when a responder did not answer within answer_time_limit_s;
// it treats the responder as wrong, opening a new attempt.
func (r *Room) answerTimeout() {
	r.mu.Lock()
	if r.phase != PhaseAnswerLocked || r.current == nil || len(r.buzzed) == 0 {
		r.mu.Unlock()
		return
	}
	entry := r.buzzed[0]
	value := r.current.value
	negative := r.current.round.NegativeOnWrong
	r.answerTimer = nil
	r.answerDeadline = 0
	r.attemptLog = append(r.attemptLog, AttemptEntry{ParticipantID: entry.ParticipantID, Nickname: entry.Nickname, ReactionMs: entry.ReactionMs, Correct: false})
	r.wrongPlayers[entry.ParticipantID] = true
	r.buzzed = nil
	r.resetLateLocked()
	r.phase = PhaseRetry
	r.lastResult = "wrong"
	r.attemptStart = time.Now().UnixMilli()
	r.armTimerLocked(r.remainingMs)
	r.mu.Unlock()

	if negative {
		r.addScore(entry.ParticipantID, -value)
	}
	r.broadcast(context.Background())
}

func (r *Room) showQuestion() {
	r.mu.Lock()
	if r.roundIndex >= len(r.rounds) {
		r.mu.Unlock()
		return
	}
	round := r.rounds[r.roundIndex]

	if round.Type == quizzes.RoundSvoya {
		if r.current == nil {
			r.mu.Unlock()
			return
		}
		r.current.questionHidden = false
		r.buzzed = nil
		r.resetLateLocked()
		r.paused = false
		r.phase = PhasePlaying
		r.attemptStart = time.Now().UnixMilli()
		r.remainingMs = r.timerFullMsLocked()
		r.armTimerLocked(r.remainingMs)
		r.mu.Unlock()
		r.broadcast(context.Background())
		return
	}

	// choice / text: start the next question
	if r.current != nil && (r.phase == PhaseCompleted || r.phase == PhaseAnswerRevealed) {
		r.qIndex++
		r.current = nil
	}

	// if the current round is out of questions, move to the next round
	for r.qIndex >= len(roundQuestions(r.rounds[r.roundIndex])) {
		if r.roundIndex+1 >= len(r.rounds) {
			r.stopTimerLocked()
			r.current = nil
			r.phase = PhaseCompleted
			r.mu.Unlock()
			r.broadcast(context.Background())
			return
		}
		r.roundIndex++
		r.qIndex = 0
		if r.rounds[r.roundIndex].Type == quizzes.RoundSvoya {
			r.stopTimerLocked()
			r.current = nil
			r.phase = PhaseWaiting
			r.mu.Unlock()
			r.broadcast(context.Background())
			return
		}
	}

	nextRound := r.rounds[r.roundIndex]
	qs := roundQuestions(nextRound)
	title := ""
	if len(nextRound.Categories) > 0 {
		title = nextRound.Categories[0].Title
	}
	r.current = &current{
		q:              qs[r.qIndex],
		categoryTitle:  title,
		round:          nextRound,
		value:          nextRound.FirstValue,
		questionHidden: false,
		revealed:       false,
	}
	r.answers = map[string]string{}
	r.phase = PhasePlaying
	r.paused = false
	r.attemptStart = time.Now().UnixMilli()
	r.remainingMs = r.timerFullMsLocked()
	r.armTimerLocked(r.remainingMs)
	r.mu.Unlock()
	r.broadcast(context.Background())
}

// completeQuestion reveals the answer; for choice/text it also scores correct answers.
func (r *Room) completeQuestion() {
	r.mu.Lock()
	if r.current == nil {
		r.mu.Unlock()
		return
	}
	r.stopTimerLocked()
	r.current.revealed = true
	r.current.questionHidden = false
	r.current.deadline = 0
	ctype := r.current.round.Type
	value := r.current.value
	var correctPIDs []string
	if ctype != quizzes.RoundSvoya {
		for pid, ans := range r.answers {
			if answerCorrect(ctype, r.current.q, ans) {
				correctPIDs = append(correctPIDs, pid)
			}
		}
	}
	if r.phase != PhaseCompleted {
		r.phase = PhaseAnswerRevealed
	}
	r.lastResult = "reveal"
	r.mu.Unlock()

	for _, pid := range correctPIDs {
		r.addScore(pid, value)
	}
	r.broadcast(context.Background())
}

// hideCurrent clears the current question so it disappears from all screens.
func (r *Room) hideCurrent() {
	r.mu.Lock()
	r.stopTimerLocked()
	r.current = nil
	r.phase = PhaseWaiting
	r.buzzed = nil
	r.resetLateLocked()
	r.paused = false
	r.mu.Unlock()
	r.broadcast(context.Background())
}

func answerCorrect(ctype string, q quizzes.Question, ans string) bool {
	if ctype == quizzes.RoundChoice {
		i, err := strconv.Atoi(ans)
		if err != nil || i < 0 || i >= len(q.Options) {
			return false
		}
		return q.Options[i].IsCorrect
	}
	return strings.EqualFold(strings.TrimSpace(ans), strings.TrimSpace(q.AnswerText))
}

// submitAnswer records a participant's answer for choice/text rounds.
func (r *Room) submitAnswer(participantID, option, text string) {
	if participantID == "" {
		return
	}
	r.mu.Lock()
	if r.phase != PhasePlaying || r.paused || r.current == nil || r.current.round.Type == quizzes.RoundSvoya {
		r.mu.Unlock()
		return
	}
	if r.current.round.Type == quizzes.RoundChoice {
		r.answers[participantID] = option
	} else {
		r.answers[participantID] = text
	}
	r.mu.Unlock()
	r.broadcast(context.Background())
}

func (r *Room) skipQuestion() {
	r.mu.Lock()
	if r.current == nil {
		r.mu.Unlock()
		return
	}
	r.answered[r.current.q.ID] = true
	r.phase = PhaseCompleted
	r.lastResult = "skip"
	r.buzzed = nil
	r.resetLateLocked()
	r.paused = false
	r.stopTimerLocked()
	r.current.deadline = 0
	r.mu.Unlock()
	r.broadcast(context.Background())
}

func (r *Room) revealAnswer() {
	r.mu.Lock()
	if r.current == nil {
		r.mu.Unlock()
		return
	}
	r.current.questionHidden = false
	r.current.revealed = true
	// No responder to score: the host is revealing the answer mid-question, so
	// the cell is finished and should not stay open on the board.
	if len(r.buzzed) == 0 {
		r.answered[r.current.q.ID] = true
		r.stopTimerLocked()
		r.current.deadline = 0
	}
	if r.phase != PhaseCompleted {
		r.phase = PhaseAnswerRevealed
	}
	r.lastResult = "reveal"
	r.mu.Unlock()
	r.broadcast(context.Background())
}

func (r *Room) markCorrect() {
	r.mu.Lock()
	if r.current == nil || len(r.buzzed) == 0 || r.current.round.Type != quizzes.RoundSvoya {
		r.mu.Unlock()
		return
	}
	entry := r.buzzed[0]
	value := r.current.value
	qid := r.current.q.ID
	r.current.revealed = true
	r.current.questionHidden = false
	r.attemptLog = append(r.attemptLog, AttemptEntry{ParticipantID: entry.ParticipantID, Nickname: entry.Nickname, ReactionMs: entry.ReactionMs, Correct: true})
	r.answered[qid] = true
	r.phase = PhaseCompleted
	r.lastResult = "correct"
	r.buzzed = nil
	r.resetLateLocked()
	r.stopTimerLocked()
	r.current.deadline = 0
	r.mu.Unlock()

	r.addScore(entry.ParticipantID, value)
	r.broadcast(context.Background())
}

func (r *Room) markWrong() {
	r.mu.Lock()
	if r.current == nil || len(r.buzzed) == 0 || r.current.round.Type != quizzes.RoundSvoya {
		r.mu.Unlock()
		return
	}
	entry := r.buzzed[0]
	value := r.current.value
	negative := r.current.round.NegativeOnWrong
	r.attemptLog = append(r.attemptLog, AttemptEntry{ParticipantID: entry.ParticipantID, Nickname: entry.Nickname, ReactionMs: entry.ReactionMs, Correct: false})
	r.wrongPlayers[entry.ParticipantID] = true
	r.buzzed = nil
	r.resetLateLocked()
	r.phase = PhaseRetry
	r.lastResult = "wrong"
	r.attemptStart = time.Now().UnixMilli()
	r.armTimerLocked(r.remainingMs)
	r.mu.Unlock()

	if negative {
		r.addScore(entry.ParticipantID, -value)
	}
	r.broadcast(context.Background())
}

func (r *Room) stop() {
	r.mu.Lock()
	r.paused = true
	if r.current != nil && r.current.deadline > 0 {
		r.remainingMs = r.current.deadline - time.Now().UnixMilli()
		if r.remainingMs < 0 {
			r.remainingMs = 0
		}
	}
	r.stopTimerLocked()
	if r.current != nil {
		r.current.deadline = 0
	}
	r.mu.Unlock()
	r.broadcast(context.Background())
}

func (r *Room) resume() {
	r.mu.Lock()
	if r.phase == PhasePlaying || r.phase == PhaseRetry {
		r.paused = false
		ms := r.remainingMs
		if ms <= 0 {
			ms = r.timerFullMsLocked()
		}
		if ms > 0 {
			r.remainingMs = ms
			r.attemptStart = time.Now().UnixMilli()
			r.armTimerLocked(ms)
		}
	}
	r.mu.Unlock()
	r.broadcast(context.Background())
}

// buzz records a participant pressing the answer button first this attempt.
// A press after the question timer expired is kept as a late request for the host.
func (r *Room) buzz(participantID, nickname string) {
	if participantID == "" {
		return
	}
	r.mu.Lock()
	if r.current == nil || r.current.round.Type != quizzes.RoundSvoya || r.current.revealed || r.wrongPlayers[participantID] {
		r.mu.Unlock()
		return
	}

	if !r.buzzOpenLocked() || len(r.buzzed) > 0 {
		// The window is closed (timer expired or already answered): ask the host.
		if r.paused && r.phase == PhasePlaying && r.lateBuzz == nil && !r.lateDenied[participantID] {
			reaction := time.Now().UnixMilli() - r.attemptStart
			if reaction < 0 {
				reaction = 0
			}
			r.lateBuzz = &BuzzEntry{ParticipantID: participantID, Nickname: nickname, ReactionMs: reaction}
			r.mu.Unlock()
			r.broadcast(context.Background())
			return
		}
		r.mu.Unlock()
		return
	}

	reaction := time.Now().UnixMilli() - r.attemptStart
	r.buzzed = []BuzzEntry{{ParticipantID: participantID, Nickname: nickname, ReactionMs: reaction}}
	r.phase = PhaseAnswerLocked
	r.remainingMs = 0
	if r.current != nil && r.current.deadline > 0 {
		r.remainingMs = r.current.deadline - time.Now().UnixMilli()
		if r.remainingMs < 0 {
			r.remainingMs = 0
		}
	}
	r.armTimerLocked(0)
	if r.answerTime > 0 {
		r.answerDeadline = time.Now().Add(time.Duration(r.answerTime) * time.Second).UnixMilli()
		r.answerTimer = time.AfterFunc(time.Duration(r.answerTime)*time.Second, r.answerTimeout)
	}
	r.mu.Unlock()
	r.broadcast(context.Background())
}

// acceptLateBuzz lets the player who pressed after the timer answer the question.
func (r *Room) acceptLateBuzz() {
	r.mu.Lock()
	if r.current == nil || r.lateBuzz == nil || r.phase != PhasePlaying {
		r.mu.Unlock()
		return
	}
	r.buzzed = []BuzzEntry{*r.lateBuzz}
	r.lateBuzz = nil
	r.phase = PhaseAnswerLocked
	r.paused = false
	r.remainingMs = 0
	r.armTimerLocked(0)
	if r.answerTime > 0 {
		r.answerDeadline = time.Now().Add(time.Duration(r.answerTime) * time.Second).UnixMilli()
		r.answerTimer = time.AfterFunc(time.Duration(r.answerTime)*time.Second, r.answerTimeout)
	}
	r.mu.Unlock()
	r.broadcast(context.Background())
}

// denyLateBuzz dismisses the request and ignores further late presses by that player.
func (r *Room) denyLateBuzz() {
	r.mu.Lock()
	if r.lateBuzz == nil {
		r.mu.Unlock()
		return
	}
	if r.lateDenied == nil {
		r.lateDenied = map[string]bool{}
	}
	r.lateDenied[r.lateBuzz.ParticipantID] = true
	r.lateBuzz = nil
	r.mu.Unlock()
	r.broadcast(context.Background())
}

// replayQuestion restarts the question timer and asks clients to play the media again.
func (r *Room) replayQuestion() {
	r.mu.Lock()
	if r.current == nil || r.current.revealed {
		r.mu.Unlock()
		return
	}
	if r.phase != PhasePlaying && r.phase != PhaseRetry {
		r.phase = PhasePlaying
	}
	r.paused = false
	r.remainingMs = 0
	r.resetLateLocked()
	r.attemptStart = time.Now().UnixMilli()
	r.replayTick++
	r.armTimerLocked(r.timerFullMsLocked())
	r.mu.Unlock()
	r.broadcast(context.Background())
}

func (r *Room) addScore(participantID string, delta int32) {
	dbctx, cancel := r.hub.dbCtx()
	defer cancel()
	if _, err := r.hub.roomsStore.AddScore(dbctx, participantID, delta); err != nil {
		r.hub.log.Error("add score", "err", err)
	}
}

func (r *Room) setRound(index int) {
	r.mu.Lock()
	if index < 0 || index >= len(r.rounds) {
		r.mu.Unlock()
		return
	}
	r.roundIndex = index
	r.current = nil
	r.phase = PhaseWaiting
	r.paused = false
	r.buzzed = nil
	r.resetLateLocked()
	r.wrongPlayers = map[string]bool{}
	r.attemptLog = nil
	r.qIndex = 0
	r.answers = map[string]string{}
	r.stopTimerLocked()
	r.mu.Unlock()

	dbctx, cancel := r.hub.dbCtx()
	defer cancel()
	if err := r.hub.roomsStore.SetRoundIndex(dbctx, r.id, int32(index)); err != nil {
		r.hub.log.Error("set round", "err", err)
	}
	r.broadcast(context.Background())
}

func (r *Room) setTheme(theme string) {
	r.mu.Lock()
	r.theme = theme
	r.mu.Unlock()
	r.broadcast(context.Background())
}

func (r *Room) finish() {
	r.mu.Lock()
	if r.status == rooms.StatusFinished {
		r.mu.Unlock()
		return
	}
	r.status = rooms.StatusFinished
	r.phase = PhaseWaiting
	r.current = nil
	r.buzzed = nil
	r.resetLateLocked()
	r.stopTimerLocked()
	r.mu.Unlock()

	dbctx, cancel := r.hub.dbCtx()
	defer cancel()
	if err := r.hub.roomsStore.Finish(dbctx, r.id); err != nil {
		r.hub.log.Error("finish room", "err", err)
	}
	r.broadcast(context.Background())
}

// Client is a single websocket connection.
type Client struct {
	room          *Room
	participantID string
	nickname      string
	isHost        bool
	send          chan []byte
}

func (c *Client) trySend(data []byte) {
	select {
	case c.send <- data:
	default:
	}
}

func (c *Client) writeLoop(ctx context.Context, conn *websocket.Conn) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case data, ok := <-c.send:
			if !ok {
				return
			}
			wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := conn.Write(wctx, websocket.MessageText, data)
			cancel()
			if err != nil {
				return
			}
		case <-ticker.C:
			pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

func (c *Client) readLoop(ctx context.Context, conn *websocket.Conn) {
	for {
		var msg struct {
			Type   string `json:"type"`
			Option string `json:"option"`
			Text   string `json:"text"`
		}
		if err := wsjson.Read(ctx, conn, &msg); err != nil {
			return
		}
		if c.isHost || c.participantID == "" {
			continue
		}
		switch msg.Type {
		case "buzz":
			c.room.buzz(c.participantID, c.nickname)
		case "answer":
			c.room.submitAnswer(c.participantID, msg.Option, msg.Text)
		}
	}
}

func mustJSON(v any) []byte {
	data, err := json.Marshal(v)
	if err != nil {
		return []byte(`{"type":"error"}`)
	}
	return data
}
func copyAnswers(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func copyBuzzEntry(e *BuzzEntry) *BuzzEntry {
	if e == nil {
		return nil
	}
	cp := *e
	return &cp
}
