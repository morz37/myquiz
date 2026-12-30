package media

import (
	"context"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"

	"myquiz/internal/db"
)

var psql = sq.StatementBuilder.PlaceholderFormat(sq.Question)

// Media kinds.
const (
	KindImage = "image"
	KindVideo = "video"
	KindAudio = "audio"
)

// Object purposes.
const (
	PurposeQuiz   = "quiz"
	PurposeAvatar = "avatar"
)

// Limits.
const (
	MaxImageBytes = int64(2) << 20
	MaxAudioBytes = int64(10) << 20
	MaxVideoBytes = int64(20) << 20
	// QuotaBytes is the total quiz storage a single host may occupy.
	QuotaBytes = int64(300) << 20
)

// Object is a stored media file. OwnerID is set for quiz media (the host) and
// RoomID for participant avatars; avatars have no owner and are not part of the
// host quota.
type Object struct {
	ID          string    `json:"id"`
	OwnerID     *string   `json:"owner_id"`
	RoomID      *string   `json:"room_id"`
	Purpose     string    `json:"purpose"`
	Key         string    `json:"-"`
	URL         string    `json:"url"`
	Kind        string    `json:"kind"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	CreatedAt   time.Time `json:"created_at"`
}

// Store tracks uploaded media objects for quota accounting, serving and cleanup.
type Store struct {
	pool    *db.DB
	baseURL string
}

// NewStore builds a media store. baseURL is the prefix media URLs are served
// from (e.g. /api/v1/media).
func NewStore(pool *db.DB, baseURL string) *Store {
	return &Store{pool: pool, baseURL: baseURL}
}

// URL builds the public, API-served URL for a storage key.
func (s *Store) URL(key string) string {
	return s.baseURL + "/" + key
}

const objectColumns = "id, owner_id, room_id, purpose, key, kind, content_type, size_bytes, created_at"

// Insert records an uploaded object and returns its id.
func (s *Store) Insert(ctx context.Context, ownerID, roomID *string, purpose, key, kind, contentType string, size int64) (string, error) {
	id := uuid.NewString()
	query, args, err := psql.
		Insert("media_objects").
		Columns("id", "owner_id", "room_id", "purpose", "key", "kind", "content_type", "size_bytes").
		Values(id, ownerID, roomID, purpose, key, kind, contentType, size).
		ToSql()
	if err != nil {
		return "", err
	}
	if _, err := s.pool.Exec(ctx, query, args...); err != nil {
		return "", err
	}
	return id, nil
}

// GetByKey returns the object stored under key.
func (s *Store) GetByKey(ctx context.Context, key string) (Object, error) {
	return s.scanOne(ctx, psql.Select(objectColumns).From("media_objects").Where("key = ?", key))
}

// SumByOwner returns the total quiz bytes stored by the owner.
func (s *Store) SumByOwner(ctx context.Context, ownerID string) (int64, error) {
	query, args, err := psql.
		Select("COALESCE(SUM(size_bytes), 0)").
		From("media_objects").
		Where("owner_id = ?", ownerID).
		Where("purpose = ?", PurposeQuiz).
		ToSql()
	if err != nil {
		return 0, err
	}
	var total int64
	err = s.pool.QueryRow(ctx, query, args...).Scan(&total)
	return total, err
}

// ListByIDs returns objects matching any of the given ids.
func (s *Store) ListByIDs(ctx context.Context, ids []string) ([]Object, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return s.scanMany(ctx, psql.Select(objectColumns).From("media_objects").Where(sq.Eq{"id": ids}))
}

// ListOrphans returns objects created before the grace window that are no
// longer referenced by any question or participant.
func (s *Store) ListOrphans(ctx context.Context, grace time.Duration) ([]Object, error) {
	sel := psql.
		Select("m.id", "m.owner_id", "m.room_id", "m.purpose", "m.key", "m.kind", "m.content_type", "m.size_bytes", "m.created_at").
		From("media_objects AS m").
		Where("m.created_at < datetime('now', ?)", fmt.Sprintf("-%d seconds", int64(grace.Seconds()))).
		Where("NOT EXISTS (SELECT 1 FROM questions q WHERE q.question_media_id = m.id OR q.answer_media_id = m.id)").
		Where("NOT EXISTS (SELECT 1 FROM participants p WHERE p.avatar_media_id = m.id)").
		Where("NOT EXISTS (SELECT 1 FROM quizzes z WHERE z.correct_sound_media_id = m.id OR z.wrong_sound_media_id = m.id)")
	return s.scanMany(ctx, sel)
}

// DeleteByID removes one object record.
func (s *Store) DeleteByID(ctx context.Context, id string) error {
	query, args, err := psql.Delete("media_objects").Where("id = ?", id).ToSql()
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, query, args...)
	return err
}

func (s *Store) scanOne(ctx context.Context, sel sq.SelectBuilder) (Object, error) {
	query, args, err := sel.ToSql()
	if err != nil {
		return Object{}, err
	}
	var o Object
	if err := s.pool.QueryRow(ctx, query, args...).Scan(
		&o.ID, &o.OwnerID, &o.RoomID, &o.Purpose, &o.Key, &o.Kind, &o.ContentType, &o.SizeBytes, &o.CreatedAt,
	); err != nil {
		return Object{}, err
	}
	o.URL = s.URL(o.Key)
	return o, nil
}

func (s *Store) scanMany(ctx context.Context, sel sq.SelectBuilder) ([]Object, error) {
	query, args, err := sel.ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	objects := []Object{}
	for rows.Next() {
		var o Object
		if err := rows.Scan(
			&o.ID, &o.OwnerID, &o.RoomID, &o.Purpose, &o.Key, &o.Kind, &o.ContentType, &o.SizeBytes, &o.CreatedAt,
		); err != nil {
			return nil, err
		}
		o.URL = s.URL(o.Key)
		objects = append(objects, o)
	}
	return objects, rows.Err()
}
