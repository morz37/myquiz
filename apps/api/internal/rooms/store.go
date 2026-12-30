package rooms

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"

	"myquiz/internal/db"
)

var psql = sq.StatementBuilder.PlaceholderFormat(sq.Question)

const (
	roomColumns        = "id, code, quiz_id, host_id, status, round_index, current_question_index, created_at, started_at, ended_at"
	participantColumns = "id, room_id, nickname, score, avatar_media_id, emoji_bg, joined_at, last_seen_at"
)

// Store persists rooms and participants using squirrel-generated SQL.
type Store struct {
	pool      *db.DB
	mediaBase string
}

// NewStore builds a rooms store. mediaBase is the prefix avatar media URLs are
// served from; avatar URLs are resolved from it on read.
func NewStore(pool *db.DB, mediaBase string) *Store {
	return &Store{pool: pool, mediaBase: mediaBase}
}

// CreateRoom creates a room for a quiz owned by the host, retrying code collisions.
func (s *Store) CreateRoom(ctx context.Context, hostID, quizID string) (Room, error) {
	ownedQuery, ownedArgs, err := psql.
		Select("1").
		From("quizzes").
		Where("id = ?", quizID).
		Where("owner_id = ?", hostID).
		ToSql()
	if err != nil {
		return Room{}, err
	}
	var one int
	if err := s.pool.QueryRow(ctx, ownedQuery, ownedArgs...).Scan(&one); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Room{}, ErrQuizNotFound
		}
		return Room{}, err
	}

	for attempt := 0; attempt < 5; attempt++ {
		code, err := generateCode()
		if err != nil {
			return Room{}, err
		}

		query, args, err := psql.
			Insert("rooms").
			Columns("id", "code", "quiz_id", "host_id").
			Values(uuid.NewString(), code, quizID, hostID).
			Suffix("RETURNING " + roomColumns).
			ToSql()
		if err != nil {
			return Room{}, err
		}

		room, err := scanRoom(s.pool.QueryRow(ctx, query, args...))
		if err != nil {
			if isUniqueViolation(err) {
				continue
			}
			return Room{}, err
		}
		return room, nil
	}
	return Room{}, errors.New("rooms: could not generate a unique code")
}

// GetRoomByCode loads a room by its code.
func (s *Store) GetRoomByCode(ctx context.Context, code string) (Room, error) {
	query, args, err := psql.
		Select(roomColumns).
		From("rooms").
		Where("code = ?", code).
		ToSql()
	if err != nil {
		return Room{}, err
	}
	room, err := scanRoom(s.pool.QueryRow(ctx, query, args...))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Room{}, ErrRoomNotFound
		}
		return Room{}, err
	}
	return room, nil
}

// GetRoomInfo returns the public summary for a room code.
func (s *Store) GetRoomInfo(ctx context.Context, code string) (RoomInfo, error) {
	query, args, err := psql.
		Select(
			"r.code", "r.status", "q.title",
			"(SELECT COUNT(*) FROM questions qu JOIN categories c ON c.id = qu.category_id JOIN rounds ro ON ro.id = c.round_id WHERE ro.quiz_id = r.quiz_id) AS question_count",
			"(SELECT COUNT(*) FROM participants WHERE participants.room_id = r.id) AS participant_count",
		).
		From("rooms AS r").
		InnerJoin("quizzes AS q ON q.id = r.quiz_id").
		Where("r.code = ?", code).
		ToSql()
	if err != nil {
		return RoomInfo{}, err
	}

	var info RoomInfo
	err = s.pool.QueryRow(ctx, query, args...).Scan(
		&info.Code, &info.Status, &info.QuizTitle, &info.QuestionCount, &info.ParticipantCount,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return RoomInfo{}, ErrRoomNotFound
		}
		return RoomInfo{}, err
	}
	return info, nil
}

// GetHostRoom loads a room scoped to its host.
func (s *Store) GetHostRoom(ctx context.Context, hostID, code string) (Room, error) {
	query, args, err := psql.
		Select(roomColumns).
		From("rooms").
		Where("code = ?", code).
		Where("host_id = ?", hostID).
		ToSql()
	if err != nil {
		return Room{}, err
	}
	room, err := scanRoom(s.pool.QueryRow(ctx, query, args...))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Room{}, ErrRoomNotFound
		}
		return Room{}, err
	}
	return room, nil
}

// CreateParticipant inserts a participant into a room.
func (s *Store) CreateParticipant(ctx context.Context, roomID, nickname string, emojis []string) (Participant, error) {
	if emojis == nil {
		emojis = []string{}
	}
	data, err := json.Marshal(emojis)
	if err != nil {
		return Participant{}, err
	}
	query, args, err := psql.
		Insert("participants").
		Columns("id", "room_id", "nickname", "emoji_bg").
		Values(uuid.NewString(), roomID, nickname, string(data)).
		Suffix("RETURNING " + participantColumns).
		ToSql()
	if err != nil {
		return Participant{}, err
	}
	participant, err := scanParticipant(s.pool.QueryRow(ctx, query, args...))
	if err != nil {
		return Participant{}, err
	}
	s.attachAvatarURLs(ctx, []*Participant{&participant})
	return participant, nil
}

// GetParticipant loads a participant by id scoped to a room.
func (s *Store) GetParticipant(ctx context.Context, id, roomID string) (Participant, error) {
	query, args, err := psql.
		Select(participantColumns).
		From("participants").
		Where("id = ?", id).
		Where("room_id = ?", roomID).
		ToSql()
	if err != nil {
		return Participant{}, err
	}
	participant, err := scanParticipant(s.pool.QueryRow(ctx, query, args...))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Participant{}, ErrNotInGame
		}
		return Participant{}, err
	}
	s.attachAvatarURLs(ctx, []*Participant{&participant})
	return participant, nil
}

// ListParticipants returns the participants of a room, newest score first.
func (s *Store) ListParticipants(ctx context.Context, roomID string) ([]Participant, error) {
	query, args, err := psql.
		Select(participantColumns).
		From("participants").
		Where("room_id = ?", roomID).
		OrderBy("score DESC", "joined_at ASC").
		ToSql()
	if err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Participant{}
	for rows.Next() {
		p, err := scanParticipant(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.attachAvatarURLs(ctx, participantPtrs(list))
	return list, nil
}

// attachAvatarURLs fills in AvatarURL from the referenced media object.
func (s *Store) attachAvatarURLs(ctx context.Context, participants []*Participant) {
	ids := map[string]bool{}
	for _, p := range participants {
		if p.AvatarMediaID != nil {
			ids[*p.AvatarMediaID] = true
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
	for _, p := range participants {
		if p.AvatarMediaID != nil {
			if key, ok := keys[*p.AvatarMediaID]; ok {
				url := s.mediaBase + "/" + key
				p.AvatarURL = &url
			}
		}
	}
}

func participantPtrs(participants []Participant) []*Participant {
	ptrs := make([]*Participant, len(participants))
	for i := range participants {
		ptrs[i] = &participants[i]
	}
	return ptrs
}

// Start marks a room as playing at the first round.
func (s *Store) Start(ctx context.Context, roomID string) error {
	query, args, err := psql.
		Update("rooms").
		Set("status", StatusPlaying).
		Set("round_index", 0).
		Set("current_question_index", -1).
		Set("started_at", sq.Expr("CURRENT_TIMESTAMP")).
		Where("id = ?", roomID).
		ToSql()
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, query, args...)
	return err
}

// SetRoundIndex persists the current round index.
func (s *Store) SetRoundIndex(ctx context.Context, roomID string, index int32) error {
	query, args, err := psql.
		Update("rooms").
		Set("round_index", index).
		Where("id = ?", roomID).
		ToSql()
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, query, args...)
	return err
}

// SetIndex persists the current question index.
func (s *Store) SetIndex(ctx context.Context, roomID string, index int32) error {
	query, args, err := psql.
		Update("rooms").
		Set("current_question_index", index).
		Where("id = ?", roomID).
		ToSql()
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, query, args...)
	return err
}

// Finish marks a room as finished.
func (s *Store) Finish(ctx context.Context, roomID string) error {
	query, args, err := psql.
		Update("rooms").
		Set("status", StatusFinished).
		Set("ended_at", sq.Expr("CURRENT_TIMESTAMP")).
		Where("id = ?", roomID).
		ToSql()
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, query, args...)
	return err
}

// AddScore adds to a participant's score and returns the new total.
func (s *Store) AddScore(ctx context.Context, participantID string, delta int32) (int32, error) {
	query, args, err := psql.
		Update("participants").
		Set("score", sq.Expr("score + ?", delta)).
		Set("last_seen_at", sq.Expr("CURRENT_TIMESTAMP")).
		Where("id = ?", participantID).
		Suffix("RETURNING score").
		ToSql()
	if err != nil {
		return 0, err
	}
	var score int32
	if err := s.pool.QueryRow(ctx, query, args...).Scan(&score); err != nil {
		return 0, err
	}
	return score, nil
}

// SetScore sets a participant's score to an absolute value, scoped to a room.
// It returns ErrNotInGame when the participant does not belong to the room.
func (s *Store) SetScore(ctx context.Context, participantID, roomID string, score int32) error {
	query, args, err := psql.
		Update("participants").
		Set("score", score).
		Set("last_seen_at", sq.Expr("CURRENT_TIMESTAMP")).
		Where("id = ?", participantID).
		Where("room_id = ?", roomID).
		ToSql()
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, query, args...)
	if err != nil {
		return err
	}
	if db.Affected(tag) == 0 {
		return ErrNotInGame
	}
	return nil
}

// ListByHost returns all rooms owned by a host, newest first.
func (s *Store) ListByHost(ctx context.Context, hostID string) ([]HostRoomSummary, error) {
	query, args, err := psql.
		Select(
			"r.id", "r.code", "q.title", "r.status", "r.created_at",
			"(SELECT COUNT(*) FROM participants WHERE participants.room_id = r.id) AS participant_count",
		).
		From("rooms AS r").
		InnerJoin("quizzes AS q ON q.id = r.quiz_id").
		Where("r.host_id = ?", hostID).
		OrderBy("r.created_at DESC").
		ToSql()
	if err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []HostRoomSummary{}
	for rows.Next() {
		var r HostRoomSummary
		if err := rows.Scan(&r.ID, &r.Code, &r.QuizTitle, &r.Status, &r.CreatedAt, &r.ParticipantCount); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// DeleteByHost removes all rooms owned by a host (cascading participants).
func (s *Store) DeleteByHost(ctx context.Context, hostID string) (int64, error) {
	query, args, err := psql.Delete("rooms").Where("host_id = ?", hostID).ToSql()
	if err != nil {
		return 0, err
	}
	tag, err := s.pool.Exec(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return db.Affected(tag), nil
}

func scanRoom(row db.Row) (Room, error) {
	var r Room
	err := row.Scan(
		&r.ID, &r.Code, &r.QuizID, &r.HostID, &r.Status,
		&r.RoundIndex, &r.CurrentQuestionIndex, &r.CreatedAt, &r.StartedAt, &r.EndedAt,
	)
	return r, err
}

func scanParticipant(row db.Row) (Participant, error) {
	var p Participant
	var emojiRaw string
	err := row.Scan(
		&p.ID, &p.RoomID, &p.Nickname, &p.Score, &p.AvatarMediaID, &emojiRaw, &p.JoinedAt, &p.LastSeenAt,
	)
	if err != nil {
		return Participant{}, err
	}
	p.Emojis = parseEmojis(emojiRaw)
	return p, nil
}

// parseEmojis decodes the stored emoji_bg JSON. A missing or malformed value
// yields an empty (never nil) slice so clients can rely on it being present.
func parseEmojis(raw string) []string {
	if raw == "" {
		return []string{}
	}
	var list []string
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return []string{}
	}
	if list == nil {
		return []string{}
	}
	out := make([]string, 0, len(list))
	for _, e := range list {
		if e != "" {
			out = append(out, e)
		}
	}
	return out
}

// SetParticipantEmojis stores a participant's card background emojis (max 3),
// scoped to the room so one room cannot change another's participant.
func (s *Store) SetParticipantEmojis(ctx context.Context, id, roomID string, emojis []string) error {
	if emojis == nil {
		emojis = []string{}
	}
	data, err := json.Marshal(emojis)
	if err != nil {
		return err
	}
	query, args, err := psql.
		Update("participants").
		Set("emoji_bg", string(data)).
		Set("last_seen_at", sq.Expr("CURRENT_TIMESTAMP")).
		Where("id = ?", id).
		Where("room_id = ?", roomID).
		ToSql()
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, query, args...)
	if err != nil {
		return err
	}
	if db.Affected(tag) == 0 {
		return ErrNotInGame
	}
	return nil
}

// SetParticipantAvatar stores the participant's avatar media object id.
func (s *Store) SetParticipantAvatar(ctx context.Context, id, avatarMediaID string) error {
	query, args, err := psql.
		Update("participants").
		Set("avatar_media_id", avatarMediaID).
		Set("last_seen_at", sq.Expr("CURRENT_TIMESTAMP")).
		Where("id = ?", id).
		ToSql()
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, query, args...)
	return err
}

func isUniqueViolation(err error) bool {
	return db.IsUniqueViolation(err)
}
