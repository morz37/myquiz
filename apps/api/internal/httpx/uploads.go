package httpx

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"

	"myquiz/internal/storage"
)

const maxUploadBytes = 10 << 20 // 10 MiB

var allowedImageTypes = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

// UploadHandler exposes media upload endpoints for hosts.
type UploadHandler struct {
	store storage.Storage
}

// NewUploadHandler builds an upload handler.
func NewUploadHandler(store storage.Storage) *UploadHandler {
	return &UploadHandler{store: store}
}

// Image handles POST /api/v1/uploads (multipart file field "file").
func (h *UploadHandler) Image(w http.ResponseWriter, r *http.Request) {
	owner, ok := UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized", "not authenticated")
		return
	}
	if h.store == nil {
		Error(w, http.StatusServiceUnavailable, "storage_unavailable", "media storage is not available")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+4096)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		Error(w, http.StatusUnprocessableEntity, "invalid_upload", "file is too large or malformed (max 10 MB)")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		Error(w, http.StatusUnprocessableEntity, "missing_file", "a file field is required")
		return
	}
	defer file.Close()

	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	head = head[:n]

	contentType := http.DetectContentType(head)
	ext, ok := allowedImageTypes[contentType]
	if !ok {
		Error(w, http.StatusUnprocessableEntity, "unsupported_type", "only PNG, JPEG, WebP or GIF images are allowed")
		return
	}

	reader := io.MultiReader(bytes.NewReader(head), file)
	key := fmt.Sprintf("quizzes/%s/%s%s", owner.ID, randomHex(8), ext)

	url, err := h.store.Upload(r.Context(), key, reader, header.Size, contentType)
	if err != nil {
		Error(w, http.StatusInternalServerError, "upload_failed", "could not store the file")
		return
	}
	JSON(w, http.StatusCreated, map[string]string{"url": url})
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
