package storage

import (
	"context"
	"io"
	"os"
	"path/filepath"
)

// Storage stores media objects under opaque keys. Objects are always served
// back through the API, so implementations only need to read and write them.
type Storage interface {
	Upload(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	Delete(ctx context.Context, key string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
}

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
