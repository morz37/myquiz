package storage

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Storage stores media objects under opaque keys. Objects are always served
// back through the API, so implementations only need to read and write them.
type Storage interface {
	Upload(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	Delete(ctx context.Context, key string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
}

// --- MinIO driver (primary) ---

// MinioStorage wraps a MinIO bucket.
type MinioStorage struct {
	client *minio.Client
	bucket string
}

// NewMinio builds a MinIO-backed storage client.
func NewMinio(endpoint, accessKey, secretKey, bucket string, useSSL bool) (*MinioStorage, error) {
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("minio client: %w", err)
	}
	return &MinioStorage{client: client, bucket: bucket}, nil
}

// EnsureBucket creates the bucket if missing. The bucket stays private: files
// are proxied through the API, never fetched from MinIO directly.
func (s *MinioStorage) EnsureBucket(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return err
	}
	if !exists {
		if err := s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{}); err != nil {
			return err
		}
	}
	return nil
}

// EnsureBucketWithRetry keeps trying to ready the bucket in the background.
func (s *MinioStorage) EnsureBucketWithRetry(ctx context.Context, log *slog.Logger, attempts int) {
	for i := 1; i <= attempts; i++ {
		if err := s.EnsureBucket(ctx); err == nil {
			log.Info("media bucket ready", "bucket", s.bucket)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
	log.Warn("media bucket not ready; uploads may fail until MinIO is available", "bucket", s.bucket)
}

// Upload stores an object.
func (s *MinioStorage) Upload(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, r, size, minio.PutObjectOptions{ContentType: contentType})
	return err
}

// Get opens an object for reading.
func (s *MinioStorage) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	// GetObject is lazy; stat to surface "not found" before the caller streams.
	if _, err := obj.Stat(); err != nil {
		obj.Close()
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return nil, os.ErrNotExist
		}
		return nil, err
	}
	return obj, nil
}

// Delete removes an object from the bucket.
func (s *MinioStorage) Delete(ctx context.Context, key string) error {
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

// --- Filesystem driver (dev fallback) ---

// FSStorage writes objects to a local directory served by the API.
type FSStorage struct {
	dir string
}

// NewFS builds a filesystem storage rooted at dir.
func NewFS(dir string) (*FSStorage, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &FSStorage{dir: dir}, nil
}

// Dir returns the directory backing the storage.
func (s *FSStorage) Dir() string { return s.dir }

func (s *FSStorage) path(key string) string {
	return filepath.Join(s.dir, filepath.Clean("/"+key))
}

// Upload writes the object.
func (s *FSStorage) Upload(_ context.Context, key string, r io.Reader, _ int64, _ string) error {
	path := s.path(key)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, r)
	return err
}

// Get opens the file backing the object.
func (s *FSStorage) Get(_ context.Context, key string) (io.ReadCloser, error) {
	f, err := os.Open(s.path(key))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, os.ErrNotExist
		}
		return nil, err
	}
	return f, nil
}

// Delete removes the file backing the object.
func (s *FSStorage) Delete(_ context.Context, key string) error {
	if err := os.Remove(s.path(key)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
