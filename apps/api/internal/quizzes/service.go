package quizzes

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrNotFound is returned when a quiz resource does not exist for the owner.
var ErrNotFound = errors.New("quiz resource not found")

// ValidationError carries a human-readable domain validation failure.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

func invalid(format string, args ...any) *ValidationError {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}

// Service applies domain validation and delegates persistence to the store.
type Service struct {
	store *Store
}

// NewService builds a quiz service.
func NewService(store *Store) *Service {
	return &Service{store: store}
}

// List returns the owner's quizzes.
func (s *Service) List(ctx context.Context, ownerID string) ([]Quiz, error) {
	return s.store.List(ctx, ownerID)
}

// Create validates and stores a new quiz.
func (s *Service) Create(ctx context.Context, ownerID string, in QuizInput) (Quiz, error) {
	if err := ValidateQuizInput(in); err != nil {
		return Quiz{}, err
	}
	return s.store.Create(ctx, ownerID, normalizeQuizInput(in))
}

// Get returns a quiz with its rounds and questions.
func (s *Service) Get(ctx context.Context, ownerID, quizID string) (QuizDetail, error) {
	return s.store.Get(ctx, ownerID, quizID)
}

// Update validates and updates a quiz's metadata.
func (s *Service) Update(ctx context.Context, ownerID, quizID string, in QuizInput) (Quiz, error) {
	if err := ValidateQuizInput(in); err != nil {
		return Quiz{}, err
	}
	return s.store.Update(ctx, ownerID, quizID, normalizeQuizInput(in))
}

// Delete removes a quiz.
func (s *Service) Delete(ctx context.Context, ownerID, quizID string) error {
	return s.store.Delete(ctx, ownerID, quizID)
}

// BoardByQuiz returns the full board for a quiz (used by the game).
func (s *Service) BoardByQuiz(ctx context.Context, quizID string) ([]Round, error) {
	return s.store.BoardByQuiz(ctx, quizID)
}

// CreateRound validates and appends a round.
func (s *Service) CreateRound(ctx context.Context, ownerID, quizID string, in RoundInput) (Round, error) {
	if err := ValidateRoundInput(in); err != nil {
		return Round{}, err
	}
	return s.store.CreateRound(ctx, ownerID, quizID, normalizeRoundInput(in))
}

// UpdateRound validates and updates a round.
func (s *Service) UpdateRound(ctx context.Context, ownerID, quizID, roundID string, in RoundInput) (Round, error) {
	if err := ValidateRoundInput(in); err != nil {
		return Round{}, err
	}
	return s.store.UpdateRound(ctx, ownerID, quizID, roundID, normalizeRoundInput(in))
}

// DeleteRound removes a round.
func (s *Service) DeleteRound(ctx context.Context, ownerID, quizID, roundID string) error {
	return s.store.DeleteRound(ctx, ownerID, quizID, roundID)
}

// ReorderRounds rewrites round positions.
func (s *Service) ReorderRounds(ctx context.Context, ownerID, quizID string, ids []string) error {
	if len(ids) == 0 {
		return invalid("round ids are required")
	}
	return s.store.ReorderRounds(ctx, ownerID, quizID, ids)
}

// CreateCategory validates and appends a category.
func (s *Service) CreateCategory(ctx context.Context, ownerID, quizID, roundID string, in CategoryInput) (Category, error) {
	if err := ValidateCategoryInput(in); err != nil {
		return Category{}, err
	}
	in.Title = strings.TrimSpace(in.Title)
	return s.store.CreateCategory(ctx, ownerID, quizID, roundID, in)
}

// UpdateCategory validates and updates a category.
func (s *Service) UpdateCategory(ctx context.Context, ownerID, quizID, categoryID string, in CategoryInput) (Category, error) {
	if err := ValidateCategoryInput(in); err != nil {
		return Category{}, err
	}
	in.Title = strings.TrimSpace(in.Title)
	return s.store.UpdateCategory(ctx, ownerID, quizID, categoryID, in)
}

// DeleteCategory removes a category.
func (s *Service) DeleteCategory(ctx context.Context, ownerID, quizID, categoryID string) error {
	return s.store.DeleteCategory(ctx, ownerID, quizID, categoryID)
}

// ReorderCategories rewrites category positions.
func (s *Service) ReorderCategories(ctx context.Context, ownerID, quizID, roundID string, ids []string) error {
	if len(ids) == 0 {
		return invalid("category ids are required")
	}
	return s.store.ReorderCategories(ctx, ownerID, quizID, roundID, ids)
}

// CreateQuestion validates and appends a question.
func (s *Service) CreateQuestion(ctx context.Context, ownerID, quizID, categoryID string, in QuestionInput) (Question, error) {
	if err := ValidateQuestionInput(in); err != nil {
		return Question{}, err
	}
	return s.store.CreateQuestion(ctx, ownerID, quizID, categoryID, normalizeQuestionInput(in))
}

// UpdateQuestion validates and updates a question.
func (s *Service) UpdateQuestion(ctx context.Context, ownerID, quizID, questionID string, in QuestionInput) (Question, error) {
	if err := ValidateQuestionInput(in); err != nil {
		return Question{}, err
	}
	return s.store.UpdateQuestion(ctx, ownerID, quizID, questionID, normalizeQuestionInput(in))
}

// DeleteQuestion removes a question.
func (s *Service) DeleteQuestion(ctx context.Context, ownerID, quizID, questionID string) error {
	return s.store.DeleteQuestion(ctx, ownerID, quizID, questionID)
}

// MediaIDs returns media ids referenced by a question, category, round or quiz.
func (s *Service) MediaIDs(ctx context.Context, scope, id string) ([]string, error) {
	return s.store.MediaIDs(ctx, scope, id)
}

// SoundMediaIDs returns the quiz's correct/wrong answer sound media ids.
func (s *Service) SoundMediaIDs(ctx context.Context, quizID string) ([]string, error) {
	return s.store.SoundMediaIDs(ctx, quizID)
}

// ValidateQuizInput checks quiz metadata fields.
func ValidateQuizInput(in QuizInput) error {
	title := strings.TrimSpace(in.Title)
	switch {
	case title == "":
		return invalid("title is required")
	case len(title) > 200:
		return invalid("title must be at most 200 characters")
	case len(in.Description) > 2000:
		return invalid("description must be at most 2000 characters")
	case in.DefaultTimeLimitS < 5 || in.DefaultTimeLimitS > 600:
		return invalid("default_time_limit_s must be between 5 and 600")
	case in.AnswerTimeLimitS != 0 && (in.AnswerTimeLimitS < 3 || in.AnswerTimeLimitS > 600):
		return invalid("answer_time_limit_s must be 0 (off) or between 3 and 600")
	case in.DefaultPoints < 0 || in.DefaultPoints > 100000:
		return invalid("default_points must be between 0 and 100000")
	}
	return nil
}

// ValidateRoundInput checks round settings.
func ValidateRoundInput(in RoundInput) error {
	title := strings.TrimSpace(in.Title)
	switch {
	case in.Type != RoundSvoya && in.Type != RoundChoice && in.Type != RoundText:
		return invalid("round type must be svoya, choice or text")
	case title == "":
		return invalid("round title is required")
	case len(title) > 200:
		return invalid("round title must be at most 200 characters")
	case in.AnswerMode != AnswerVoice && in.AnswerMode != AnswerText:
		return invalid("answer_mode must be voice or text")
	case in.QuestionDisplay != DisplayText && in.QuestionDisplay != DisplayCategoryValue:
		return invalid("question_display must be text or category_value")
	case in.FirstValue < 0 || in.FirstValue > 100000:
		return invalid("first_value must be between 0 and 100000")
	case in.ValueStep < 0 || in.ValueStep > 100000:
		return invalid("value_step must be between 0 and 100000")
	case in.ColumnCount < 1 || in.ColumnCount > 20:
		return invalid("column_count must be between 1 and 20")
	}
	return nil
}

// ValidateCategoryInput checks a category payload.
func ValidateCategoryInput(in CategoryInput) error {
	title := strings.TrimSpace(in.Title)
	switch {
	case title == "":
		return invalid("category title is required")
	case len(title) > 200:
		return invalid("category title must be at most 200 characters")
	}
	return nil
}

// ValidateQuestionInput checks a question payload.
func ValidateQuestionInput(in QuestionInput) error {
	hasMedia := in.QuestionMediaID != nil && strings.TrimSpace(*in.QuestionMediaID) != ""
	hasAnswerMedia := in.AnswerMediaID != nil && strings.TrimSpace(*in.AnswerMediaID) != ""
	switch {
	case strings.TrimSpace(in.QuestionText) == "" && !hasMedia:
		return invalid("question text or a media file is required")
	case len(in.QuestionText) > 2000:
		return invalid("question text must be at most 2000 characters")
	case strings.TrimSpace(in.AnswerText) == "" && !hasAnswerMedia:
		return invalid("answer text or a media file is required")
	case len(in.AnswerText) > 2000:
		return invalid("answer text must be at most 2000 characters")
	case in.ColumnIndex < 0 || in.ColumnIndex > 100:
		return invalid("column_index must be between 0 and 100")
	}

	if len(in.Options) > 0 {
		if len(in.Options) < 2 || len(in.Options) > 8 {
			return invalid("a question must have between 2 and 8 options")
		}
		correct := 0
		for _, o := range in.Options {
			if strings.TrimSpace(o.Text) == "" {
				return invalid("option text must not be empty")
			}
			if o.IsCorrect {
				correct++
			}
		}
		if correct != 1 {
			return invalid("exactly one option must be correct")
		}
	}
	return nil
}

func normalizeQuizInput(in QuizInput) QuizInput {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.CorrectSoundMediaID = trimPtr(in.CorrectSoundMediaID)
	in.WrongSoundMediaID = trimPtr(in.WrongSoundMediaID)
	return in
}

func normalizeRoundInput(in RoundInput) RoundInput {
	in.Title = strings.TrimSpace(in.Title)
	in.HostComment = strings.TrimSpace(in.HostComment)
	return in
}

func normalizeQuestionInput(in QuestionInput) QuestionInput {
	in.QuestionText = strings.TrimSpace(in.QuestionText)
	in.AnswerText = strings.TrimSpace(in.AnswerText)
	in.QuestionMediaID = trimPtr(in.QuestionMediaID)
	in.AnswerMediaID = trimPtr(in.AnswerMediaID)
	return in
}

func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*p)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
