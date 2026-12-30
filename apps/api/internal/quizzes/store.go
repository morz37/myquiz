package quizzes

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"

	"myquiz/internal/db"
)

var psql = sq.StatementBuilder.PlaceholderFormat(sq.Question)

const (
	quizColumns     = "id, owner_id, title, description, default_time_limit_s, answer_time_limit_s, default_points, show_scores, correct_sound_media_id, wrong_sound_media_id, created_at, updated_at"
	roundColumns    = "id, quiz_id, type, title, host_comment, negative_on_wrong, answer_mode, first_value, value_step, column_count, timer_enabled, question_display, host_picks_responder, position, created_at, updated_at"
	categoryColumns = "id, round_id, title, host_comment, position, created_at, updated_at"
	questionColumns = "id, category_id, column_index, question_text, answer_text, question_media_id, answer_media_id, options, position, created_at, updated_at"
)

func columnValues(first, step, count int32) []int32 {
	if count < 0 {
		count = 0
	}
	values := make([]int32, 0, count)
	for i := int32(0); i < count; i++ {
		values = append(values, first+i*step)
	}
	return values
}

// Store persists quizzes, rounds, categories and questions.
type Store struct {
	pool      *db.DB
	mediaBase string
}

// NewStore builds a quiz store. mediaBase is the prefix media URLs are served
// from; question media URLs are resolved from it on read.
func NewStore(pool *db.DB, mediaBase string) *Store {
	return &Store{pool: pool, mediaBase: mediaBase}
}

// --- Quiz ---

// List returns the owner's quizzes with question counts, newest first.
func (s *Store) List(ctx context.Context, ownerID string) ([]Quiz, error) {
	query, args, err := psql.
		Select(
			"q.id", "q.owner_id", "q.title", "q.description",
			"q.default_time_limit_s", "q.answer_time_limit_s", "q.default_points",
			"q.correct_sound_media_id", "q.wrong_sound_media_id",
			"q.created_at", "q.updated_at",
			"(SELECT COUNT(*) FROM questions qu JOIN categories c ON c.id = qu.category_id JOIN rounds r ON r.id = c.round_id WHERE r.quiz_id = q.id) AS question_count",
		).
		From("quizzes AS q").
		Where("q.owner_id = ?", ownerID).
		OrderBy("q.created_at DESC").
		ToSql()
	if err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Quiz{}
	for rows.Next() {
		var q Quiz
		if err := rows.Scan(
			&q.ID, &q.OwnerID, &q.Title, &q.Description,
			&q.DefaultTimeLimitS, &q.AnswerTimeLimitS, &q.DefaultPoints,
			&q.CorrectSoundMediaID, &q.WrongSoundMediaID,
			&q.CreatedAt, &q.UpdatedAt, &q.QuestionCount,
		); err != nil {
			return nil, err
		}
		list = append(list, q)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range list {
		s.attachQuizSoundURLs(ctx, &list[i])
	}
	return list, nil
}

// Create inserts a new quiz.
func (s *Store) Create(ctx context.Context, ownerID string, in QuizInput) (Quiz, error) {
	query, args, err := psql.
		Insert("quizzes").
		Columns("id", "owner_id", "title", "description", "default_time_limit_s", "answer_time_limit_s", "default_points", "show_scores", "correct_sound_media_id", "wrong_sound_media_id").
		Values(uuid.NewString(), ownerID, in.Title, in.Description, in.DefaultTimeLimitS, in.AnswerTimeLimitS, in.DefaultPoints, in.ShowScores, in.CorrectSoundMediaID, in.WrongSoundMediaID).
		Suffix("RETURNING " + quizColumns).
		ToSql()
	if err != nil {
		return Quiz{}, err
	}
	quiz, err := scanQuiz(s.pool.QueryRow(ctx, query, args...))
	if err != nil {
		return Quiz{}, err
	}
	s.attachQuizSoundURLs(ctx, &quiz)
	return quiz, nil
}

// Get returns a quiz with rounds, categories and questions, scoped to the owner.
func (s *Store) Get(ctx context.Context, ownerID, quizID string) (QuizDetail, error) {
	quiz, err := s.getQuiz(ctx, s.pool, ownerID, quizID)
	if err != nil {
		return QuizDetail{}, err
	}
	rounds, count, err := s.loadBoard(ctx, s.pool, quizID)
	if err != nil {
		return QuizDetail{}, err
	}
	quiz.QuestionCount = count
	return QuizDetail{Quiz: quiz, Rounds: rounds}, nil
}

// Update updates a quiz's metadata, scoped to the owner.
func (s *Store) Update(ctx context.Context, ownerID, quizID string, in QuizInput) (Quiz, error) {
	query, args, err := psql.
		Update("quizzes").
		Set("title", in.Title).
		Set("description", in.Description).
		Set("default_time_limit_s", in.DefaultTimeLimitS).
		Set("answer_time_limit_s", in.AnswerTimeLimitS).
		Set("default_points", in.DefaultPoints).
		Set("show_scores", in.ShowScores).
		Set("correct_sound_media_id", in.CorrectSoundMediaID).
		Set("wrong_sound_media_id", in.WrongSoundMediaID).
		Set("updated_at", sq.Expr("CURRENT_TIMESTAMP")).
		Where("id = ?", quizID).
		Where("owner_id = ?", ownerID).
		Suffix("RETURNING " + quizColumns).
		ToSql()
	if err != nil {
		return Quiz{}, err
	}
	quiz, err := scanQuiz(s.pool.QueryRow(ctx, query, args...))
	if err != nil {
		return Quiz{}, err
	}
	s.attachQuizSoundURLs(ctx, &quiz)
	return quiz, nil
}

// Delete removes a quiz (cascading), scoped to the owner.
func (s *Store) Delete(ctx context.Context, ownerID, quizID string) error {
	query, args, err := psql.Delete("quizzes").Where("id = ?", quizID).Where("owner_id = ?", ownerID).ToSql()
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, query, args...)
	if err != nil {
		return err
	}
	if db.Affected(tag) == 0 {
		return ErrNotFound
	}
	return nil
}

// BoardByQuiz returns the quiz's rounds with categories and questions (no ownership check).
func (s *Store) BoardByQuiz(ctx context.Context, quizID string) ([]Round, error) {
	rounds, _, err := s.loadBoard(ctx, s.pool, quizID)
	return rounds, err
}

// QuizMeta returns a quiz's title, time limits, score visibility and the
// correct/wrong answer sound URLs (no ownership check).
func (s *Store) QuizMeta(ctx context.Context, quizID string) (string, int32, int32, bool, *string, *string, error) {
	query, args, err := psql.
		Select(
			"title", "default_time_limit_s", "answer_time_limit_s", "show_scores",
			"(SELECT key FROM media_objects WHERE id = quizzes.correct_sound_media_id) AS correct_key",
			"(SELECT key FROM media_objects WHERE id = quizzes.wrong_sound_media_id) AS wrong_key",
		).
		From("quizzes").
		Where("id = ?", quizID).
		ToSql()
	if err != nil {
		return "", 0, 0, true, nil, nil, err
	}
	var title string
	var tls int32
	var atl int32
	var showScores bool
	var correctKey, wrongKey sql.NullString
	if err := s.pool.QueryRow(ctx, query, args...).Scan(&title, &tls, &atl, &showScores, &correctKey, &wrongKey); err != nil {
		return "", 0, 0, true, nil, nil, err
	}
	var correctURL, wrongURL *string
	if correctKey.Valid {
		u := s.mediaBase + "/" + correctKey.String
		correctURL = &u
	}
	if wrongKey.Valid {
		u := s.mediaBase + "/" + wrongKey.String
		wrongURL = &u
	}
	return title, tls, atl, showScores, correctURL, wrongURL, nil
}

// --- Rounds ---

// CreateRound appends a round to an owned quiz.
func (s *Store) CreateRound(ctx context.Context, ownerID, quizID string, in RoundInput) (Round, error) {
	if err := s.quizOwned(ctx, s.pool, ownerID, quizID); err != nil {
		return Round{}, err
	}
	position, err := s.nextPosition(ctx, s.pool, "rounds", "quiz_id", quizID)
	if err != nil {
		return Round{}, err
	}
	query, args, err := psql.
		Insert("rounds").
		Columns("id", "quiz_id", "type", "title", "host_comment", "negative_on_wrong", "answer_mode", "first_value", "value_step", "column_count", "timer_enabled", "question_display", "host_picks_responder", "position").
		Values(uuid.NewString(), quizID, in.Type, in.Title, in.HostComment, in.NegativeOnWrong, in.AnswerMode, in.FirstValue, in.ValueStep, in.ColumnCount, in.TimerEnabled, in.QuestionDisplay, in.HostPicksResponder, position).
		Suffix("RETURNING " + roundColumns).
		ToSql()
	if err != nil {
		return Round{}, err
	}
	round, err := scanRound(s.pool.QueryRow(ctx, query, args...))
	if err != nil {
		return Round{}, err
	}
	round.Values = columnValues(round.FirstValue, round.ValueStep, round.ColumnCount)

	// choice/text rounds keep their questions in a single container category.
	if round.Type != RoundSvoya {
		catQuery, catArgs, err := psql.
			Insert("categories").
			Columns("id", "round_id", "title", "host_comment", "position").
			Values(uuid.NewString(), round.ID, "Вопросы", "", 0).
			ToSql()
		if err != nil {
			return Round{}, err
		}
		if _, err := s.pool.Exec(ctx, catQuery, catArgs...); err != nil {
			return Round{}, err
		}
	}
	return round, nil
}

// UpdateRound updates a round's settings.
func (s *Store) UpdateRound(ctx context.Context, ownerID, quizID, roundID string, in RoundInput) (Round, error) {
	if err := s.quizOwned(ctx, s.pool, ownerID, quizID); err != nil {
		return Round{}, err
	}
	query, args, err := psql.
		Update("rounds").
		Set("type", in.Type).
		Set("title", in.Title).
		Set("host_comment", in.HostComment).
		Set("negative_on_wrong", in.NegativeOnWrong).
		Set("answer_mode", in.AnswerMode).
		Set("first_value", in.FirstValue).
		Set("value_step", in.ValueStep).
		Set("column_count", in.ColumnCount).
		Set("timer_enabled", in.TimerEnabled).
		Set("question_display", in.QuestionDisplay).
		Set("host_picks_responder", in.HostPicksResponder).
		Set("updated_at", sq.Expr("CURRENT_TIMESTAMP")).
		Where("id = ?", roundID).
		Where("quiz_id = ?", quizID).
		Suffix("RETURNING " + roundColumns).
		ToSql()
	if err != nil {
		return Round{}, err
	}
	round, err := scanRound(s.pool.QueryRow(ctx, query, args...))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Round{}, ErrNotFound
		}
		return Round{}, err
	}
	round.Values = columnValues(round.FirstValue, round.ValueStep, round.ColumnCount)
	return round, nil
}

// DeleteRound removes a round with its categories and questions.
func (s *Store) DeleteRound(ctx context.Context, ownerID, quizID, roundID string) error {
	if err := s.quizOwned(ctx, s.pool, ownerID, quizID); err != nil {
		return err
	}
	return s.deleteWhere(ctx, "rounds", "id", roundID, "quiz_id", quizID)
}

// ReorderRounds sets round positions.
func (s *Store) ReorderRounds(ctx context.Context, ownerID, quizID string, ids []string) error {
	if err := s.quizOwned(ctx, s.pool, ownerID, quizID); err != nil {
		return err
	}
	return s.reorder(ctx, "rounds", "quiz_id", quizID, ids)
}

// --- Categories ---

// CreateCategory appends a category to an owned round.
func (s *Store) CreateCategory(ctx context.Context, ownerID, quizID, roundID string, in CategoryInput) (Category, error) {
	if err := s.roundOwned(ctx, s.pool, quizID, roundID); err != nil {
		return Category{}, err
	}
	position, err := s.nextPosition(ctx, s.pool, "categories", "round_id", roundID)
	if err != nil {
		return Category{}, err
	}
	query, args, err := psql.
		Insert("categories").
		Columns("id", "round_id", "title", "host_comment", "position").
		Values(uuid.NewString(), roundID, in.Title, in.HostComment, position).
		Suffix("RETURNING " + categoryColumns).
		ToSql()
	if err != nil {
		return Category{}, err
	}
	return scanCategory(s.pool.QueryRow(ctx, query, args...))
}

// UpdateCategory updates a category.
func (s *Store) UpdateCategory(ctx context.Context, ownerID, quizID, categoryID string, in CategoryInput) (Category, error) {
	if err := s.categoryOwned(ctx, s.pool, quizID, categoryID); err != nil {
		return Category{}, err
	}
	query, args, err := psql.
		Update("categories").
		Set("title", in.Title).
		Set("host_comment", in.HostComment).
		Set("updated_at", sq.Expr("CURRENT_TIMESTAMP")).
		Where("id = ?", categoryID).
		Suffix("RETURNING " + categoryColumns).
		ToSql()
	if err != nil {
		return Category{}, err
	}
	return scanCategory(s.pool.QueryRow(ctx, query, args...))
}

// DeleteCategory removes a category with its questions.
func (s *Store) DeleteCategory(ctx context.Context, ownerID, quizID, categoryID string) error {
	if err := s.categoryOwned(ctx, s.pool, quizID, categoryID); err != nil {
		return err
	}
	return s.deleteWhere(ctx, "categories", "id", categoryID)
}

// ReorderCategories sets category positions within a round.
func (s *Store) ReorderCategories(ctx context.Context, ownerID, quizID, roundID string, ids []string) error {
	if err := s.roundOwned(ctx, s.pool, quizID, roundID); err != nil {
		return err
	}
	return s.reorder(ctx, "categories", "round_id", roundID, ids)
}

// --- Questions ---

// CreateQuestion appends a question to an owned category.
func (s *Store) CreateQuestion(ctx context.Context, ownerID, quizID, categoryID string, in QuestionInput) (Question, error) {
	if err := s.categoryOwned(ctx, s.pool, quizID, categoryID); err != nil {
		return Question{}, err
	}
	position, err := s.nextPosition(ctx, s.pool, "questions", "category_id", categoryID)
	if err != nil {
		return Question{}, err
	}
	query, args, err := psql.
		Insert("questions").
		Columns("id", "category_id", "column_index", "question_text", "answer_text", "question_media_id", "answer_media_id", "options", "position").
		Values(uuid.NewString(), categoryID, in.ColumnIndex, in.QuestionText, in.AnswerText, in.QuestionMediaID, in.AnswerMediaID, optionsJSON(in.Options), position).
		Suffix("RETURNING " + questionColumns).
		ToSql()
	if err != nil {
		return Question{}, err
	}
	question, err := scanQuestion(s.pool.QueryRow(ctx, query, args...))
	if err != nil {
		return Question{}, err
	}
	s.attachMediaURLs(ctx, []*Question{&question})
	return question, nil
}

// UpdateQuestion updates a question.
func (s *Store) UpdateQuestion(ctx context.Context, ownerID, quizID, questionID string, in QuestionInput) (Question, error) {
	if err := s.questionOwned(ctx, s.pool, quizID, questionID); err != nil {
		return Question{}, err
	}
	query, args, err := psql.
		Update("questions").
		Set("column_index", in.ColumnIndex).
		Set("question_text", in.QuestionText).
		Set("answer_text", in.AnswerText).
		Set("question_media_id", in.QuestionMediaID).
		Set("answer_media_id", in.AnswerMediaID).
		Set("options", optionsJSON(in.Options)).
		Set("updated_at", sq.Expr("CURRENT_TIMESTAMP")).
		Where("id = ?", questionID).
		Suffix("RETURNING " + questionColumns).
		ToSql()
	if err != nil {
		return Question{}, err
	}
	question, err := scanQuestion(s.pool.QueryRow(ctx, query, args...))
	if err != nil {
		return Question{}, err
	}
	s.attachMediaURLs(ctx, []*Question{&question})
	return question, nil
}

// DeleteQuestion removes a question.
func (s *Store) DeleteQuestion(ctx context.Context, ownerID, quizID, questionID string) error {
	if err := s.questionOwned(ctx, s.pool, quizID, questionID); err != nil {
		return err
	}
	return s.deleteWhere(ctx, "questions", "id", questionID)
}

// MediaIDs returns the non-empty question and answer media ids referenced by
// the given scope (question, category, round or quiz).
func (s *Store) MediaIDs(ctx context.Context, scope, id string) ([]string, error) {
	sel := psql.Select("qu.question_media_id", "qu.answer_media_id").From("questions AS qu")
	switch scope {
	case MediaScopeQuestion:
		sel = sel.Where("qu.id = ?", id)
	case MediaScopeCategory:
		sel = sel.
			InnerJoin("categories AS c ON c.id = qu.category_id").
			Where("c.id = ?", id)
	case MediaScopeRound:
		sel = sel.
			InnerJoin("categories AS c ON c.id = qu.category_id").
			InnerJoin("rounds AS r ON r.id = c.round_id").
			Where("c.round_id = ?", id)
	case MediaScopeQuiz:
		sel = sel.
			InnerJoin("categories AS c ON c.id = qu.category_id").
			InnerJoin("rounds AS r ON r.id = c.round_id").
			Where("r.quiz_id = ?", id)
	default:
		return nil, fmt.Errorf("unknown media scope %q", scope)
	}

	query, args, err := sel.ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	seen := map[string]bool{}
	ids := []string{}
	for rows.Next() {
		var questionID, answerID *string
		if err := rows.Scan(&questionID, &answerID); err != nil {
			return nil, err
		}
		for _, v := range []*string{questionID, answerID} {
			if v != nil && *v != "" && !seen[*v] {
				seen[*v] = true
				ids = append(ids, *v)
			}
		}
	}
	return ids, rows.Err()
}

// --- helpers ---

func (s *Store) loadBoard(ctx context.Context, q db.DBTX, quizID string) ([]Round, int64, error) {
	rounds, err := s.loadRounds(ctx, q, quizID)
	if err != nil {
		return nil, 0, err
	}
	categories, err := s.loadCategories(ctx, q, quizID)
	if err != nil {
		return nil, 0, err
	}
	questions, err := s.loadQuestions(ctx, q, quizID)
	if err != nil {
		return nil, 0, err
	}

	byCategory := map[string][]Question{}
	for _, qu := range questions {
		byCategory[qu.CategoryID] = append(byCategory[qu.CategoryID], qu)
	}
	byRound := map[string][]Category{}
	for i := range categories {
		if list, ok := byCategory[categories[i].ID]; ok {
			categories[i].Questions = list
		}
		byRound[categories[i].RoundID] = append(byRound[categories[i].RoundID], categories[i])
	}
	for i := range rounds {
		if list, ok := byRound[rounds[i].ID]; ok {
			rounds[i].Categories = list
		}
	}
	return rounds, int64(len(questions)), nil
}

func (s *Store) loadRounds(ctx context.Context, q db.DBTX, quizID string) ([]Round, error) {
	query, args, err := psql.Select(roundColumns).From("rounds").Where("quiz_id = ?", quizID).OrderBy("position", "created_at").ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	rounds := []Round{}
	for rows.Next() {
		r, err := scanRound(rows)
		if err != nil {
			return nil, err
		}
		r.Values = columnValues(r.FirstValue, r.ValueStep, r.ColumnCount)
		r.Categories = []Category{}
		rounds = append(rounds, r)
	}
	return rounds, rows.Err()
}

func (s *Store) loadCategories(ctx context.Context, q db.DBTX, quizID string) ([]Category, error) {
	query, args, err := psql.
		Select("c.id", "c.round_id", "c.title", "c.host_comment", "c.position", "c.created_at", "c.updated_at").
		From("categories AS c").
		InnerJoin("rounds AS r ON r.id = c.round_id").
		Where("r.quiz_id = ?", quizID).
		OrderBy("r.position", "c.position", "c.created_at").
		ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	categories := []Category{}
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		c.Questions = []Question{}
		categories = append(categories, c)
	}
	return categories, rows.Err()
}

func (s *Store) loadQuestions(ctx context.Context, q db.DBTX, quizID string) ([]Question, error) {
	query, args, err := psql.
		Select("qu.id", "qu.category_id", "qu.column_index", "qu.question_text", "qu.answer_text", "qu.question_media_id", "qu.answer_media_id", "qu.options", "qu.position", "qu.created_at", "qu.updated_at").
		From("questions AS qu").
		InnerJoin("categories AS c ON c.id = qu.category_id").
		InnerJoin("rounds AS r ON r.id = c.round_id").
		Where("r.quiz_id = ?", quizID).
		OrderBy("r.position", "c.position", "qu.position", "qu.column_index", "qu.created_at").
		ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	questions := []Question{}
	for rows.Next() {
		qu, err := scanQuestion(rows)
		if err != nil {
			return nil, err
		}
		questions = append(questions, qu)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.attachMediaURLs(ctx, questionPtrs(questions))
	return questions, nil
}

// attachMediaURLs fills in QuestionMediaURL/AnswerMediaURL from the referenced
// media objects. Failures are non-fatal: the URLs stay nil.
func (s *Store) attachMediaURLs(ctx context.Context, questions []*Question) {
	ids := map[string]bool{}
	for _, qu := range questions {
		if qu.QuestionMediaID != nil {
			ids[*qu.QuestionMediaID] = true
		}
		if qu.AnswerMediaID != nil {
			ids[*qu.AnswerMediaID] = true
		}
	}
	if len(ids) == 0 {
		return
	}
	list := make([]string, 0, len(ids))
	for id := range ids {
		list = append(list, id)
	}
	query, args, err := psql.Select("id", "key").From("media_objects").Where(sq.Eq{"id": list}).ToSql()
	if err != nil {
		return
	}
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return
	}
	defer rows.Close()

	keys := map[string]string{}
	for rows.Next() {
		var id, key string
		if err := rows.Scan(&id, &key); err != nil {
			return
		}
		keys[id] = key
	}
	for _, qu := range questions {
		if qu.QuestionMediaID != nil {
			if key, ok := keys[*qu.QuestionMediaID]; ok {
				url := s.mediaBase + "/" + key
				qu.QuestionMediaURL = &url
			}
		}
		if qu.AnswerMediaID != nil {
			if key, ok := keys[*qu.AnswerMediaID]; ok {
				url := s.mediaBase + "/" + key
				qu.AnswerMediaURL = &url
			}
		}
	}
}

// attachQuizSoundURLs fills in CorrectSoundURL/WrongSoundURL from the referenced
// media objects. Failures are non-fatal: the URLs stay nil.
func (s *Store) attachQuizSoundURLs(ctx context.Context, quiz *Quiz) {
	ids := map[string]bool{}
	if quiz.CorrectSoundMediaID != nil {
		ids[*quiz.CorrectSoundMediaID] = true
	}
	if quiz.WrongSoundMediaID != nil {
		ids[*quiz.WrongSoundMediaID] = true
	}
	if len(ids) == 0 {
		return
	}
	list := make([]string, 0, len(ids))
	for id := range ids {
		list = append(list, id)
	}
	query, args, err := psql.Select("id", "key").From("media_objects").Where(sq.Eq{"id": list}).ToSql()
	if err != nil {
		return
	}
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return
	}
	defer rows.Close()

	keys := map[string]string{}
	for rows.Next() {
		var id, key string
		if err := rows.Scan(&id, &key); err != nil {
			return
		}
		keys[id] = key
	}
	if quiz.CorrectSoundMediaID != nil {
		if key, ok := keys[*quiz.CorrectSoundMediaID]; ok {
			url := s.mediaBase + "/" + key
			quiz.CorrectSoundURL = &url
		}
	}
	if quiz.WrongSoundMediaID != nil {
		if key, ok := keys[*quiz.WrongSoundMediaID]; ok {
			url := s.mediaBase + "/" + key
			quiz.WrongSoundURL = &url
		}
	}
}

// SoundMediaIDs returns the quiz's correct/wrong answer sound media ids.
func (s *Store) SoundMediaIDs(ctx context.Context, quizID string) ([]string, error) {
	query, args, err := psql.
		Select("correct_sound_media_id", "wrong_sound_media_id").
		From("quizzes").
		Where("id = ?", quizID).
		ToSql()
	if err != nil {
		return nil, err
	}
	var correct, wrong *string
	if err := s.pool.QueryRow(ctx, query, args...).Scan(&correct, &wrong); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	ids := []string{}
	for _, v := range []*string{correct, wrong} {
		if v != nil && *v != "" {
			ids = append(ids, *v)
		}
	}
	return ids, nil
}

func questionPtrs(questions []Question) []*Question {
	ptrs := make([]*Question, len(questions))
	for i := range questions {
		ptrs[i] = &questions[i]
	}
	return ptrs
}

func (s *Store) getQuiz(ctx context.Context, q db.DBTX, ownerID, quizID string) (Quiz, error) {
	query, args, err := psql.Select(quizColumns).From("quizzes").Where("id = ?", quizID).Where("owner_id = ?", ownerID).ToSql()
	if err != nil {
		return Quiz{}, err
	}
	quiz, err := scanQuiz(q.QueryRow(ctx, query, args...))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Quiz{}, ErrNotFound
		}
		return Quiz{}, err
	}
	s.attachQuizSoundURLs(ctx, &quiz)
	return quiz, nil
}

func (s *Store) quizOwned(ctx context.Context, q db.DBTX, ownerID, quizID string) error {
	return s.exists(ctx, q, psql.Select("1").From("quizzes").Where("id = ?", quizID).Where("owner_id = ?", ownerID))
}

func (s *Store) roundOwned(ctx context.Context, q db.DBTX, quizID, roundID string) error {
	return s.exists(ctx, q, psql.Select("1").From("rounds").Where("id = ?", roundID).Where("quiz_id = ?", quizID))
}

func (s *Store) categoryOwned(ctx context.Context, q db.DBTX, quizID, categoryID string) error {
	return s.exists(ctx, q, psql.
		Select("1").
		From("categories AS c").
		InnerJoin("rounds AS r ON r.id = c.round_id").
		Where("c.id = ?", categoryID).
		Where("r.quiz_id = ?", quizID))
}

func (s *Store) questionOwned(ctx context.Context, q db.DBTX, quizID, questionID string) error {
	return s.exists(ctx, q, psql.
		Select("1").
		From("questions AS qu").
		InnerJoin("categories AS c ON c.id = qu.category_id").
		InnerJoin("rounds AS r ON r.id = c.round_id").
		Where("qu.id = ?", questionID).
		Where("r.quiz_id = ?", quizID))
}

func (s *Store) exists(ctx context.Context, q db.DBTX, sel sq.SelectBuilder) error {
	query, args, err := sel.ToSql()
	if err != nil {
		return err
	}
	var one int
	if err := q.QueryRow(ctx, query, args...).Scan(&one); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

func (s *Store) nextPosition(ctx context.Context, q db.DBTX, table, scopeCol, scopeVal string) (int32, error) {
	query, args, err := psql.
		Select("COALESCE(MAX(position), -1) + 1").
		From(table).
		Where(scopeCol+" = ?", scopeVal).
		ToSql()
	if err != nil {
		return 0, err
	}
	var position int32
	if err := q.QueryRow(ctx, query, args...).Scan(&position); err != nil {
		return 0, err
	}
	return position, nil
}

func (s *Store) deleteWhere(ctx context.Context, table string, conds ...string) error {
	b := psql.Delete(table)
	for i := 0; i+1 < len(conds); i += 2 {
		b = b.Where(conds[i]+" = ?", conds[i+1])
	}
	query, args, err := b.ToSql()
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, query, args...)
	if err != nil {
		return err
	}
	if db.Affected(tag) == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) reorder(ctx context.Context, table, scopeCol, scopeVal string, ids []string) error {
	for position, id := range ids {
		query, args, err := psql.
			Update(table).
			Set("position", position).
			Set("updated_at", sq.Expr("CURRENT_TIMESTAMP")).
			Where("id = ?", id).
			Where(scopeCol+" = ?", scopeVal).
			ToSql()
		if err != nil {
			return err
		}
		tag, err := s.pool.Exec(ctx, query, args...)
		if err != nil {
			return err
		}
		if db.Affected(tag) == 0 {
			return ErrNotFound
		}
	}
	return nil
}

func scanQuiz(row db.Row) (Quiz, error) {
	var q Quiz
	err := row.Scan(
		&q.ID, &q.OwnerID, &q.Title, &q.Description,
		&q.DefaultTimeLimitS, &q.AnswerTimeLimitS, &q.DefaultPoints, &q.ShowScores,
		&q.CorrectSoundMediaID, &q.WrongSoundMediaID, &q.CreatedAt, &q.UpdatedAt,
	)
	return q, err
}

func scanRound(row db.Row) (Round, error) {
	var r Round
	err := row.Scan(
		&r.ID, &r.QuizID, &r.Type, &r.Title, &r.HostComment, &r.NegativeOnWrong, &r.AnswerMode,
		&r.FirstValue, &r.ValueStep, &r.ColumnCount, &r.TimerEnabled, &r.QuestionDisplay,
		&r.HostPicksResponder, &r.Position, &r.CreatedAt, &r.UpdatedAt,
	)
	return r, err
}

func scanCategory(row db.Row) (Category, error) {
	var c Category
	err := row.Scan(&c.ID, &c.RoundID, &c.Title, &c.HostComment, &c.Position, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func scanQuestion(row db.Row) (Question, error) {
	var q Question
	var optionsRaw []byte
	err := row.Scan(
		&q.ID, &q.CategoryID, &q.ColumnIndex, &q.QuestionText, &q.AnswerText,
		&q.QuestionMediaID, &q.AnswerMediaID, &optionsRaw, &q.Position, &q.CreatedAt, &q.UpdatedAt,
	)
	if err != nil {
		return q, err
	}
	q.Options = []Option{}
	if len(optionsRaw) > 0 {
		_ = json.Unmarshal(optionsRaw, &q.Options)
	}
	return q, nil
}

func optionsJSON(options []OptionInput) string {
	if len(options) == 0 {
		return "[]"
	}
	type jopt struct {
		Text      string `json:"text"`
		IsCorrect bool   `json:"is_correct"`
	}
	list := make([]jopt, 0, len(options))
	for _, o := range options {
		list = append(list, jopt{Text: o.Text, IsCorrect: o.IsCorrect})
	}
	b, err := json.Marshal(list)
	if err != nil {
		return "[]"
	}
	return string(b)
}
