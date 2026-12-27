package httpx

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	"myquiz/internal/media"
	"myquiz/internal/storage"
)

// Overall request cap — the largest allowed file (video) plus multipart overhead.
const maxMediaBodyBytes = media.MaxVideoBytes + (1 << 20)

// uploadFormMemory keeps small files in memory; larger ones spill to temp files.
const uploadFormMemory = 4 << 20

type mediaType struct {
	kind        string
	ext         string
	contentType string
	maxBytes    int64
	label       string
}

var mediaTypes = map[string]mediaType{
	"image/png":  {kind: media.KindImage, ext: ".png", contentType: "image/png", maxBytes: media.MaxImageBytes, label: "изображение"},
	"image/jpeg": {kind: media.KindImage, ext: ".jpg", contentType: "image/jpeg", maxBytes: media.MaxImageBytes, label: "изображение"},
	"image/webp": {kind: media.KindImage, ext: ".webp", contentType: "image/webp", maxBytes: media.MaxImageBytes, label: "изображение"},
	"image/gif":  {kind: media.KindImage, ext: ".gif", contentType: "image/gif", maxBytes: media.MaxImageBytes, label: "изображение"},
	"image/avif": {kind: media.KindImage, ext: ".avif", contentType: "image/avif", maxBytes: media.MaxImageBytes, label: "изображение"},

	"video/mp4":       {kind: media.KindVideo, ext: ".mp4", contentType: "video/mp4", maxBytes: media.MaxVideoBytes, label: "видео"},
	"video/webm":      {kind: media.KindVideo, ext: ".webm", contentType: "video/webm", maxBytes: media.MaxVideoBytes, label: "видео"},
	"video/quicktime": {kind: media.KindVideo, ext: ".mov", contentType: "video/quicktime", maxBytes: media.MaxVideoBytes, label: "видео"},

	"audio/mpeg":      {kind: media.KindAudio, ext: ".mp3", contentType: "audio/mpeg", maxBytes: media.MaxAudioBytes, label: "аудиофрагмент"},
	"audio/mp4":       {kind: media.KindAudio, ext: ".m4a", contentType: "audio/mp4", maxBytes: media.MaxAudioBytes, label: "аудиофрагмент"},
	"audio/x-m4a":     {kind: media.KindAudio, ext: ".m4a", contentType: "audio/mp4", maxBytes: media.MaxAudioBytes, label: "аудиофрагмент"},
	"audio/aac":       {kind: media.KindAudio, ext: ".aac", contentType: "audio/aac", maxBytes: media.MaxAudioBytes, label: "аудиофрагмент"},
	"audio/ogg":       {kind: media.KindAudio, ext: ".ogg", contentType: "audio/ogg", maxBytes: media.MaxAudioBytes, label: "аудиофрагмент"},
	"application/ogg": {kind: media.KindAudio, ext: ".ogg", contentType: "audio/ogg", maxBytes: media.MaxAudioBytes, label: "аудиофрагмент"},
	"audio/wav":       {kind: media.KindAudio, ext: ".wav", contentType: "audio/wav", maxBytes: media.MaxAudioBytes, label: "аудиофрагмент"},
	"audio/wave":      {kind: media.KindAudio, ext: ".wav", contentType: "audio/wav", maxBytes: media.MaxAudioBytes, label: "аудиофрагмент"},
	"audio/x-wav":     {kind: media.KindAudio, ext: ".wav", contentType: "audio/wav", maxBytes: media.MaxAudioBytes, label: "аудиофрагмент"},
	"audio/webm":      {kind: media.KindAudio, ext: ".weba", contentType: "audio/webm", maxBytes: media.MaxAudioBytes, label: "аудиофрагмент"},
	"audio/flac":      {kind: media.KindAudio, ext: ".flac", contentType: "audio/flac", maxBytes: media.MaxAudioBytes, label: "аудиофрагмент"},
	"audio/x-flac":    {kind: media.KindAudio, ext: ".flac", contentType: "audio/flac", maxBytes: media.MaxAudioBytes, label: "аудиофрагмент"},
}

// Extension fallback for formats that sniff as generic or are not detected at all.
var mediaExtMime = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".webp": "image/webp", ".gif": "image/gif", ".avif": "image/avif",
	".mp4": "video/mp4", ".m4v": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime",
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".aac": "audio/aac",
	".ogg": "audio/ogg", ".oga": "audio/ogg", ".opus": "audio/ogg",
	".wav": "audio/wav", ".flac": "audio/flac", ".weba": "audio/webm",
}

const supportedTypesMessage = "поддерживаются изображения (PNG, JPEG, WebP, GIF, AVIF), видео (MP4, WebM, MOV) и музыка (MP3, M4A, AAC, OGG, WAV, FLAC)"

func normalizeMime(value string) string {
	if value == "" {
		return ""
	}
	if mt, _, err := mime.ParseMediaType(value); err == nil {
		return strings.ToLower(mt)
	}
	return strings.ToLower(strings.TrimSpace(value))
}

// classifyMedia resolves the media type from the declared content type, the
// sniffed bytes and, as a fallback, the file extension.
func classifyMedia(declared, sniffed, filename string) (mediaType, bool) {
	if mt, ok := mediaTypes[normalizeMime(declared)]; ok {
		return mt, true
	}
	if mt, ok := mediaTypes[normalizeMime(sniffed)]; ok {
		return mt, true
	}
	if mimeName, ok := mediaExtMime[strings.ToLower(filepath.Ext(filename))]; ok {
		if mt, ok := mediaTypes[mimeName]; ok {
			return mt, true
		}
	}
	return mediaType{}, false
}

func formatMegabytes(bytes int64) string {
	return fmt.Sprintf("%d МБ", bytes>>20)
}

// deniedSniffedTypes are active content types that must never be stored or
// served, even when the declared content type claims an allowed image/video.
var deniedSniffedTypes = map[string]bool{
	"text/html":             true,
	"application/xhtml+xml": true,
	"image/svg+xml":         true,
	"text/xml":              true,
	"application/xml":       true,
}

// classifyAndValidate resolves the media type and rejects files whose real
// content contradicts the declared type or is active content.
func classifyAndValidate(declared, sniffed, filename string) (mediaType, bool) {
	if deniedSniffedTypes[normalizeMime(sniffed)] {
		return mediaType{}, false
	}
	mt, ok := classifyMedia(declared, sniffed, filename)
	if !ok {
		return mediaType{}, false
	}
	// If the sniffed bytes resolve to a known media type of a different kind
	// than the declared one, the file is not what it claims to be.
	if sniffedMT, ok := mediaTypes[normalizeMime(sniffed)]; ok && sniffedMT.kind != mt.kind {
		return mediaType{}, false
	}
	return mt, true
}

// UploadHandler exposes media upload endpoints for hosts.
type UploadHandler struct {
	store storage.Storage
	media *media.Store
}

// NewUploadHandler builds an upload handler.
func NewUploadHandler(store storage.Storage, mediaStore *media.Store) *UploadHandler {
	return &UploadHandler{store: store, media: mediaStore}
}

// Media handles POST /api/v1/uploads (multipart file field "file") for hosts.
func (h *UploadHandler) Media(w http.ResponseWriter, r *http.Request) {
	owner, ok := UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized", "not authenticated")
		return
	}
	if h.store == nil || h.media == nil {
		Error(w, http.StatusServiceUnavailable, "storage_unavailable", "media storage is not available")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxMediaBodyBytes+4096)
	if err := r.ParseMultipartForm(uploadFormMemory); err != nil {
		Error(w, http.StatusUnprocessableEntity, "invalid_upload",
			fmt.Sprintf("файл слишком большой или повреждён (максимум %s)", formatMegabytes(media.MaxVideoBytes)))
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

	mt, ok := classifyAndValidate(header.Header.Get("Content-Type"), http.DetectContentType(head), header.Filename)
	if !ok {
		Error(w, http.StatusUnprocessableEntity, "unsupported_type", "неподдерживаемый формат файла: "+supportedTypesMessage)
		return
	}

	if header.Size > mt.maxBytes {
		Error(w, http.StatusUnprocessableEntity, "file_too_large",
			fmt.Sprintf("%s не должно превышать %s", mt.label, formatMegabytes(mt.maxBytes)))
		return
	}

	used, err := h.media.SumByOwner(r.Context(), owner.ID)
	if err != nil {
		Error(w, http.StatusInternalServerError, "internal_error", "could not check storage quota")
		return
	}
	if used+header.Size > media.QuotaBytes {
		remaining := media.QuotaBytes - used
		if remaining < 0 {
			remaining = 0
		}
		Error(w, http.StatusRequestEntityTooLarge, "quota_exceeded",
			fmt.Sprintf("недостаточно места в хранилище: занято %s из 300 МБ, свободно %s",
				formatMegabytes(used), formatMegabytes(remaining)))
		return
	}

	reader := io.MultiReader(bytes.NewReader(head), file)
	key := fmt.Sprintf("quizzes/%s/%s%s", owner.ID, randomHex(12), mt.ext)

	if err := h.store.Upload(r.Context(), key, reader, header.Size, mt.contentType); err != nil {
		Error(w, http.StatusInternalServerError, "upload_failed", "could not store the file")
		return
	}
	mediaID, err := h.media.Insert(r.Context(), &owner.ID, nil, media.PurposeQuiz, key, mt.kind, mt.contentType, header.Size)
	if err != nil {
		_ = h.store.Delete(r.Context(), key)
		Error(w, http.StatusInternalServerError, "upload_failed", "could not register the file")
		return
	}

	JSON(w, http.StatusCreated, map[string]any{
		"id":         mediaID,
		"url":        h.media.URL(key),
		"kind":       mt.kind,
		"size_bytes": header.Size,
	})
}

// Usage handles GET /api/v1/storage — the host's storage usage and remaining quota.
func (h *UploadHandler) Usage(w http.ResponseWriter, r *http.Request) {
	owner, ok := UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized", "not authenticated")
		return
	}
	if h.media == nil {
		Error(w, http.StatusServiceUnavailable, "storage_unavailable", "media storage is not available")
		return
	}

	used, err := h.media.SumByOwner(r.Context(), owner.ID)
	if err != nil {
		Error(w, http.StatusInternalServerError, "internal_error", "could not read storage usage")
		return
	}
	remaining := media.QuotaBytes - used
	if remaining < 0 {
		remaining = 0
	}
	JSON(w, http.StatusOK, map[string]any{
		"used_bytes":      used,
		"limit_bytes":     media.QuotaBytes,
		"remaining_bytes": remaining,
	})
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
