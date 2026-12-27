package httpx

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"myquiz/internal/media"
	"myquiz/internal/quizzes"
	"myquiz/internal/storage"
	"myquiz/internal/users"
)

// QuizHandler exposes quiz authoring endpoints for authenticated hosts.
type QuizHandler struct {
	svc   *quizzes.Service
	media *media.Store
	store storage.Storage
}

// NewQuizHandler builds a quiz handler. The media store and storage are used to
// release files that are no longer referenced by any question.
func NewQuizHandler(svc *quizzes.Service, mediaStore *media.Store, st storage.Storage) *QuizHandler {
	return &QuizHandler{svc: svc, media: mediaStore, store: st}
}

type quizRequest struct {
	Title             string `json:"title"`
	Description       string `json:"description"`
	DefaultTimeLimitS int32  `json:"default_time_limit_s"`
	AnswerTimeLimitS  int32  `json:"answer_time_limit_s"`
	DefaultPoints     int32  `json:"default_points"`
	ShowScores        bool   `json:"show_scores"`
}

type roundRequest struct {
	Type               string `json:"type"`
	Title              string `json:"title"`
	HostComment        string `json:"host_comment"`
	NegativeOnWrong    bool   `json:"negative_on_wrong"`
	AnswerMode         string `json:"answer_mode"`
	FirstValue         int32  `json:"first_value"`
	ValueStep          int32  `json:"value_step"`
	ColumnCount        int32  `json:"column_count"`
	TimerEnabled       bool   `json:"timer_enabled"`
	QuestionDisplay    string `json:"question_display"`
	HostPicksResponder bool   `json:"host_picks_responder"`
}

type categoryRequest struct {
	Title       string `json:"title"`
	HostComment string `json:"host_comment"`
}

type questionRequest struct {
	ColumnIndex      int32           `json:"column_index"`
	QuestionText     string          `json:"question_text"`
	AnswerText       string          `json:"answer_text"`
	QuestionMediaURL *string         `json:"question_media_url"`
	AnswerMediaURL   *string         `json:"answer_media_url"`
	Options          []optionRequest `json:"options"`
}

type optionRequest struct {
	Text      string `json:"text"`
	IsCorrect bool   `json:"is_correct"`
}

type reorderRequest struct {
	IDs []string `json:"ids"`
}

func (q quizRequest) toInput() quizzes.QuizInput {
	return quizzes.QuizInput{
		Title:             q.Title,
		Description:       q.Description,
		DefaultTimeLimitS: q.DefaultTimeLimitS,
		AnswerTimeLimitS:  q.AnswerTimeLimitS,
		DefaultPoints:     q.DefaultPoints,
		ShowScores:        q.ShowScores,
	}
}

func (r roundRequest) toInput() quizzes.RoundInput {
	return quizzes.RoundInput{
		Type:               r.Type,
		Title:              r.Title,
		HostComment:        r.HostComment,
		NegativeOnWrong:    r.NegativeOnWrong,
		AnswerMode:         r.AnswerMode,
		FirstValue:         r.FirstValue,
		ValueStep:          r.ValueStep,
		ColumnCount:        r.ColumnCount,
		TimerEnabled:       r.TimerEnabled,
		QuestionDisplay:    r.QuestionDisplay,
		HostPicksResponder: r.HostPicksResponder,
	}
}

func (c categoryRequest) toInput() quizzes.CategoryInput {
	return quizzes.CategoryInput{Title: c.Title, HostComment: c.HostComment}
}

func (q questionRequest) toInput() quizzes.QuestionInput {
	options := make([]quizzes.OptionInput, 0, len(q.Options))
	for _, o := range q.Options {
		options = append(options, quizzes.OptionInput{Text: o.Text, IsCorrect: o.IsCorrect})
	}
	return quizzes.QuestionInput{
		ColumnIndex:      q.ColumnIndex,
		QuestionText:     q.QuestionText,
		AnswerText:       q.AnswerText,
		QuestionMediaURL: q.QuestionMediaURL,
		AnswerMediaURL:   q.AnswerMediaURL,
		Options:          options,
	}
}

// List handles GET /api/v1/quizzes.
func (h *QuizHandler) List(w http.ResponseWriter, r *http.Request) {
	owner, ok := UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized", "not authenticated")
		return
	}
	list, err := h.svc.List(r.Context(), owner.ID)
	if err != nil {
		writeQuizError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"quizzes": list})
}

// Create handles POST /api/v1/quizzes.
func (h *QuizHandler) Create(w http.ResponseWriter, r *http.Request) {
	owner, ok := UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized", "not authenticated")
		return
	}
	var req quizRequest
	if !decode(w, r, &req) {
		return
	}
	quiz, err := h.svc.Create(r.Context(), owner.ID, req.toInput())
	if err != nil {
		writeQuizError(w, err)
		return
	}
	JSON(w, http.StatusCreated, quiz)
}

// Get handles GET /api/v1/quizzes/{quizID}.
func (h *QuizHandler) Get(w http.ResponseWriter, r *http.Request) {
	owner, quizID, ok := h.ownerAndQuiz(w, r)
	if !ok {
		return
	}
	detail, err := h.svc.Get(r.Context(), owner.ID, quizID)
	if err != nil {
		writeQuizError(w, err)
		return
	}
	JSON(w, http.StatusOK, detail)
}

// Update handles PUT /api/v1/quizzes/{quizID}.
func (h *QuizHandler) Update(w http.ResponseWriter, r *http.Request) {
	owner, quizID, ok := h.ownerAndQuiz(w, r)
	if !ok {
		return
	}
	var req quizRequest
	if !decode(w, r, &req) {
		return
	}
	quiz, err := h.svc.Update(r.Context(), owner.ID, quizID, req.toInput())
	if err != nil {
		writeQuizError(w, err)
		return
	}
	JSON(w, http.StatusOK, quiz)
}

// Delete handles DELETE /api/v1/quizzes/{quizID}.
func (h *QuizHandler) Delete(w http.ResponseWriter, r *http.Request) {
	owner, quizID, ok := h.ownerAndQuiz(w, r)
	if !ok {
		return
	}
	urls := h.mediaURLs(r.Context(), quizzes.MediaScopeQuiz, quizID)
	if err := h.svc.Delete(r.Context(), owner.ID, quizID); err != nil {
		writeQuizError(w, err)
		return
	}
	h.cleanupMedia(r.Context(), owner.ID, urls, nil)
	JSON(w, http.StatusNoContent, nil)
}

// CreateRound handles POST /api/v1/quizzes/{quizID}/rounds.
func (h *QuizHandler) CreateRound(w http.ResponseWriter, r *http.Request) {
	owner, quizID, ok := h.ownerAndQuiz(w, r)
	if !ok {
		return
	}
	var req roundRequest
	if !decode(w, r, &req) {
		return
	}
	round, err := h.svc.CreateRound(r.Context(), owner.ID, quizID, req.toInput())
	if err != nil {
		writeQuizError(w, err)
		return
	}
	JSON(w, http.StatusCreated, round)
}

// UpdateRound handles PUT /api/v1/quizzes/{quizID}/rounds/{roundID}.
func (h *QuizHandler) UpdateRound(w http.ResponseWriter, r *http.Request) {
	owner, quizID, ok := h.ownerAndQuiz(w, r)
	if !ok {
		return
	}
	var req roundRequest
	if !decode(w, r, &req) {
		return
	}
	round, err := h.svc.UpdateRound(r.Context(), owner.ID, quizID, chi.URLParam(r, "roundID"), req.toInput())
	if err != nil {
		writeQuizError(w, err)
		return
	}
	JSON(w, http.StatusOK, round)
}

// DeleteRound handles DELETE /api/v1/quizzes/{quizID}/rounds/{roundID}.
func (h *QuizHandler) DeleteRound(w http.ResponseWriter, r *http.Request) {
	owner, quizID, ok := h.ownerAndQuiz(w, r)
	if !ok {
		return
	}
	roundID := chi.URLParam(r, "roundID")
	urls := h.mediaURLs(r.Context(), quizzes.MediaScopeRound, roundID)
	if err := h.svc.DeleteRound(r.Context(), owner.ID, quizID, roundID); err != nil {
		writeQuizError(w, err)
		return
	}
	h.cleanupMedia(r.Context(), owner.ID, urls, nil)
	JSON(w, http.StatusNoContent, nil)
}

// ReorderRounds handles PUT /api/v1/quizzes/{quizID}/rounds/reorder.
func (h *QuizHandler) ReorderRounds(w http.ResponseWriter, r *http.Request) {
	owner, quizID, ok := h.ownerAndQuiz(w, r)
	if !ok {
		return
	}
	var req reorderRequest
	if !decode(w, r, &req) {
		return
	}
	if err := h.svc.ReorderRounds(r.Context(), owner.ID, quizID, req.IDs); err != nil {
		writeQuizError(w, err)
		return
	}
	JSON(w, http.StatusNoContent, nil)
}

// CreateCategory handles POST /api/v1/quizzes/{quizID}/rounds/{roundID}/categories.
func (h *QuizHandler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	owner, quizID, ok := h.ownerAndQuiz(w, r)
	if !ok {
		return
	}
	var req categoryRequest
	if !decode(w, r, &req) {
		return
	}
	category, err := h.svc.CreateCategory(r.Context(), owner.ID, quizID, chi.URLParam(r, "roundID"), req.toInput())
	if err != nil {
		writeQuizError(w, err)
		return
	}
	JSON(w, http.StatusCreated, category)
}

// UpdateCategory handles PUT /api/v1/quizzes/{quizID}/categories/{categoryID}.
func (h *QuizHandler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	owner, quizID, ok := h.ownerAndQuiz(w, r)
	if !ok {
		return
	}
	var req categoryRequest
	if !decode(w, r, &req) {
		return
	}
	category, err := h.svc.UpdateCategory(r.Context(), owner.ID, quizID, chi.URLParam(r, "categoryID"), req.toInput())
	if err != nil {
		writeQuizError(w, err)
		return
	}
	JSON(w, http.StatusOK, category)
}

// DeleteCategory handles DELETE /api/v1/quizzes/{quizID}/categories/{categoryID}.
func (h *QuizHandler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	owner, quizID, ok := h.ownerAndQuiz(w, r)
	if !ok {
		return
	}
	categoryID := chi.URLParam(r, "categoryID")
	urls := h.mediaURLs(r.Context(), quizzes.MediaScopeCategory, categoryID)
	if err := h.svc.DeleteCategory(r.Context(), owner.ID, quizID, categoryID); err != nil {
		writeQuizError(w, err)
		return
	}
	h.cleanupMedia(r.Context(), owner.ID, urls, nil)
	JSON(w, http.StatusNoContent, nil)
}

// ReorderCategories handles PUT /api/v1/quizzes/{quizID}/rounds/{roundID}/categories/reorder.
func (h *QuizHandler) ReorderCategories(w http.ResponseWriter, r *http.Request) {
	owner, quizID, ok := h.ownerAndQuiz(w, r)
	if !ok {
		return
	}
	var req reorderRequest
	if !decode(w, r, &req) {
		return
	}
	if err := h.svc.ReorderCategories(r.Context(), owner.ID, quizID, chi.URLParam(r, "roundID"), req.IDs); err != nil {
		writeQuizError(w, err)
		return
	}
	JSON(w, http.StatusNoContent, nil)
}

// CreateQuestion handles POST /api/v1/quizzes/{quizID}/categories/{categoryID}/questions.
func (h *QuizHandler) CreateQuestion(w http.ResponseWriter, r *http.Request) {
	owner, quizID, ok := h.ownerAndQuiz(w, r)
	if !ok {
		return
	}
	var req questionRequest
	if !decode(w, r, &req) {
		return
	}
	question, err := h.svc.CreateQuestion(r.Context(), owner.ID, quizID, chi.URLParam(r, "categoryID"), req.toInput())
	if err != nil {
		writeQuizError(w, err)
		return
	}
	JSON(w, http.StatusCreated, question)
}

// UpdateQuestion handles PUT /api/v1/quizzes/{quizID}/questions/{questionID}.
func (h *QuizHandler) UpdateQuestion(w http.ResponseWriter, r *http.Request) {
	owner, quizID, ok := h.ownerAndQuiz(w, r)
	if !ok {
		return
	}
	questionID := chi.URLParam(r, "questionID")
	var req questionRequest
	if !decode(w, r, &req) {
		return
	}
	oldURLs := h.mediaURLs(r.Context(), quizzes.MediaScopeQuestion, questionID)
	question, err := h.svc.UpdateQuestion(r.Context(), owner.ID, quizID, questionID, req.toInput())
	if err != nil {
		writeQuizError(w, err)
		return
	}
	keep := []string{}
	if question.QuestionMediaURL != nil {
		keep = append(keep, *question.QuestionMediaURL)
	}
	if question.AnswerMediaURL != nil {
		keep = append(keep, *question.AnswerMediaURL)
	}
	h.cleanupMedia(r.Context(), owner.ID, oldURLs, keep)
	JSON(w, http.StatusOK, question)
}

// DeleteQuestion handles DELETE /api/v1/quizzes/{quizID}/questions/{questionID}.
func (h *QuizHandler) DeleteQuestion(w http.ResponseWriter, r *http.Request) {
	owner, quizID, ok := h.ownerAndQuiz(w, r)
	if !ok {
		return
	}
	questionID := chi.URLParam(r, "questionID")
	urls := h.mediaURLs(r.Context(), quizzes.MediaScopeQuestion, questionID)
	if err := h.svc.DeleteQuestion(r.Context(), owner.ID, quizID, questionID); err != nil {
		writeQuizError(w, err)
		return
	}
	h.cleanupMedia(r.Context(), owner.ID, urls, nil)
	JSON(w, http.StatusNoContent, nil)
}

// mediaURLs collects media URLs for a resource; failures are non-fatal and only
// logged, since they must not block the main operation.
func (h *QuizHandler) mediaURLs(ctx context.Context, scope, id string) []string {
	if h.media == nil {
		return nil
	}
	urls, err := h.svc.MediaURLs(ctx, scope, id)
	if err != nil {
		slog.Default().Warn("could not load media urls", "scope", scope, "id", id, "err", err)
		return nil
	}
	return urls
}

// cleanupMedia removes the owner's media objects among urls that are not in keep.
func (h *QuizHandler) cleanupMedia(ctx context.Context, ownerID string, urls, keep []string) {
	if h.media == nil || h.store == nil || len(urls) == 0 {
		return
	}
	kept := make(map[string]bool, len(keep))
	for _, u := range keep {
		kept[u] = true
	}
	removed := make([]string, 0, len(urls))
	for _, u := range urls {
		if !kept[u] {
			removed = append(removed, u)
		}
	}
	if len(removed) == 0 {
		return
	}
	objects, err := h.media.ListByURLs(ctx, ownerID, removed)
	if err != nil {
		slog.Default().Warn("could not load media objects for cleanup", "owner", ownerID, "err", err)
		return
	}
	for _, o := range objects {
		if err := h.store.Delete(ctx, o.Key); err != nil {
			slog.Default().Warn("could not delete media object", "key", o.Key, "err", err)
		}
		if err := h.media.DeleteByURL(ctx, ownerID, o.URL); err != nil {
			slog.Default().Warn("could not delete media record", "url", o.URL, "err", err)
		}
	}
}

func (h *QuizHandler) ownerAndQuiz(w http.ResponseWriter, r *http.Request) (users.User, string, bool) {
	owner, ok := UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized", "not authenticated")
		return users.User{}, "", false
	}
	return owner, chi.URLParam(r, "quizID"), true
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := decodeJSON(r, dst); err != nil {
		Error(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON")
		return false
	}
	return true
}

func writeQuizError(w http.ResponseWriter, err error) {
	var ve *quizzes.ValidationError
	switch {
	case errors.As(err, &ve):
		Error(w, http.StatusUnprocessableEntity, "validation_error", ve.Message)
	case errors.Is(err, quizzes.ErrNotFound):
		Error(w, http.StatusNotFound, "not_found", "quiz resource not found")
	default:
		Error(w, http.StatusInternalServerError, "internal_error", "internal error")
	}
}
