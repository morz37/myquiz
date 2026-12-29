package httpx

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"myquiz/internal/media"
	"myquiz/internal/storage"
)

// MediaHandler streams stored media objects through the API. Files are served
// from the private backend under an unguessable key, so the bucket never has to
// be public and the stored references never depend on the storage provider.
type MediaHandler struct {
	store storage.Storage
	media *media.Store
}

// NewMediaHandler builds a media handler.
func NewMediaHandler(store storage.Storage, mediaStore *media.Store) *MediaHandler {
	return &MediaHandler{store: store, media: mediaStore}
}

// Serve handles GET /api/v1/media/*.
func (m *MediaHandler) Serve(w http.ResponseWriter, r *http.Request) {
	if m.store == nil || m.media == nil {
		Error(w, http.StatusServiceUnavailable, "storage_unavailable", "media storage is not available")
		return
	}
	key := strings.TrimPrefix(path.Clean("/"+chi.URLParam(r, "*")), "/")
	if key == "" || strings.Contains(key, "..") {
		Error(w, http.StatusNotFound, "not_found", "media not found")
		return
	}

	obj, err := m.media.GetByKey(r.Context(), key)
	if err != nil {
		Error(w, http.StatusNotFound, "not_found", "media not found")
		return
	}

	rc, err := m.store.Get(r.Context(), key)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			Error(w, http.StatusNotFound, "not_found", "media not found")
			return
		}
		Error(w, http.StatusInternalServerError, "internal_error", "could not read the file")
		return
	}
	defer rc.Close()

	hd := w.Header()
	hd.Set("Content-Type", obj.ContentType)
	hd.Set("Content-Length", strconv.FormatInt(obj.SizeBytes, 10))
	hd.Set("Cache-Control", "public, max-age=31536000, immutable")
	hd.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
}
