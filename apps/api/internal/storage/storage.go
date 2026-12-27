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

// Storage stores media objects and returns their public URLs.
type Storage interface {
	Upload(ctx context.Context, key string, r io.Reader, size int64, contentType string) (string, error)
	Delete(ctx context.Context, key string) error
}

// --- MinIO driver (primary) ---

// MinioStorage wraps a MinIO bucket.
type MinioStorage struct {
	client    *minio.Client
	bucket    string
	publicURL string
}

// NewMinio builds a MinIO-backed storage client.
func NewMinio(endpoint, accessKey, secretKey, bucket, publicURL string, useSSL bool) (*MinioStorage, error) {
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("minio client: %w", err)
	}
	return &MinioStorage{client: client, bucket: bucket, publicURL: publicURL}, nil
}

// EnsureBucket creates the bucket if missing and sets a public-read policy.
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

	policy := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow",` +
		`"Principal":{"AWS":["*"]},"Action":["s3:GetObject"],` +
		`"Resource":["arn:aws:s3:::` + s.bucket + `/*"]}]}`
	return s.client.SetBucketPolicy(ctx, s.bucket, policy)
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

// Upload stores an object and returns its public URL.
func (s *MinioStorage) Upload(ctx context.Context, key string, r io.Reader, size int64, contentType string) (string, error) {
	_, err := s.client.PutObject(ctx, s.bucket, key, r, size, minio.PutObjectOptions{ContentType: contentType})
	if err != nil {
		return "", err
	}
	return s.publicURL + "/" + key, nil
}

// Delete removes an object from the bucket.
func (s *MinioStorage) Delete(ctx context.Context, key string) error {
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

// --- Filesystem driver (dev fallback) ---

// FSStorage writes objects to a local directory served by the API.
type FSStorage struct {
	dir       string
	publicURL string
}

// NewFS builds a filesystem storage rooted at dir.
func NewFS(dir, publicURL string) (*FSStorage, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &FSStorage{dir: dir, publicURL: publicURL}, nil
}

// Dir returns the directory backing the storage.
func (s *FSStorage) Dir() string { return s.dir }

// Upload writes the object and returns its public URL.
func (s *FSStorage) Upload(_ context.Context, key string, r io.Reader, _ int64, _ string) (string, error) {
	path := filepath.Join(s.dir, filepath.Clean("/"+key))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := io.Copy(f, r); err != nil {
		return "", err
	}
	return s.publicURL + "/" + key, nil
}

// Delete removes the file backing the object.
func (s *FSStorage) Delete(_ context.Context, key string) error {
	path := filepath.Join(s.dir, filepath.Clean("/"+key))
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
