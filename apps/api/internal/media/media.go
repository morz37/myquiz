package media

import (
	"context"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

// Media kinds.
const (
	KindImage = "image"
	KindVideo = "video"
	KindAudio = "audio"
)

// Limits.
const (
	MaxImageBytes = int64(2) << 20
	MaxAudioBytes = int64(10) << 20
	MaxVideoBytes = int64(20) << 20
	// QuotaBytes is the total storage a single host may occupy.
	QuotaBytes = int64(300) << 20
)

// Object is a stored media file owned by a host.
type Object struct {
	ID          string    `json:"id"`
	OwnerID     string    `json:"owner_id"`
	Key         string    `json:"-"`
	URL         string    `json:"url"`
	Kind        string    `json:"kind"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	CreatedAt   time.Time `json:"created_at"`
}

// Store tracks uploaded media objects for quota accounting and cleanup.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore builds a media store.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Insert records an uploaded object.
func (s *Store) Insert(ctx context.Context, ownerID, key, url, kind, contentType string, size int64) error {
	query, args, err := psql.
		Insert("media_objects").
		Columns("id", "owner_id", "key", "url", "kind", "content_type", "size_bytes").
		Values(uuid.NewString(), ownerID, key, url, kind, contentType, size).
		ToSql()
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, query, args...)
	return err
}

// SumByOwner returns the total bytes stored by the owner.
func (s *Store) SumByOwner(ctx context.Context, ownerID string) (int64, error) {
	query, args, err := psql.
		Select("COALESCE(SUM(size_bytes), 0)").
		From("media_objects").
		Where("owner_id = ?", ownerID).
		ToSql()
	if err != nil {
		return 0, err
	}
	var total int64
	err = s.pool.QueryRow(ctx, query, args...).Scan(&total)
	return total, err
}

// ListByURLs returns the owner's objects matching any of the URLs.
func (s *Store) ListByURLs(ctx context.Context, ownerID string, urls []string) ([]Object, error) {
	if len(urls) == 0 {
		return nil, nil
	}
	query, args, err := psql.
		Select("id", "owner_id", "key", "url", "kind", "content_type", "size_bytes", "created_at").
		From("media_objects").
		Where("owner_id = ?", ownerID).
		Where(sq.Eq{"url": urls}).
		ToSql()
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
		if err := rows.Scan(&o.ID, &o.OwnerID, &o.Key, &o.URL, &o.Kind, &o.ContentType, &o.SizeBytes, &o.CreatedAt); err != nil {
			return nil, err
		}
		objects = append(objects, o)
	}
	return objects, rows.Err()
}

// DeleteByURL removes the owner's object with the given URL.
func (s *Store) DeleteByURL(ctx context.Context, ownerID, url string) error {
	query, args, err := psql.
		Delete("media_objects").
		Where("owner_id = ?", ownerID).
		Where("url = ?", url).
		ToSql()
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, query, args...)
	return err
}
