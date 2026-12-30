package httpx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"myquiz/internal/auth"
	"myquiz/internal/game"
	"myquiz/internal/media"
	"myquiz/internal/rooms"
	"myquiz/internal/storage"
)

// RoomHandler exposes host room endpoints and participant session endpoints.
type RoomHandler struct {
	svc     *rooms.Service
	hub     *game.Hub
	storage storage.Storage
	media   *media.Store
	secure  bool
}

// Participant avatars are small selfies with their own size cap.
const maxAvatarBytes = 10 << 20 // 10 MiB

var allowedAvatarTypes = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

// NewRoomHandler builds a rooms handler.
func NewRoomHandler(svc *rooms.Service, hub *game.Hub, st storage.Storage, mediaStore *media.Store, secure bool) *RoomHandler {
	return &RoomHandler{svc: svc, hub: hub, storage: st, media: mediaStore, secure: secure}
}

// Avatar handles POST /r/{code}/avatar — stores the participant's photo.
func (h *RoomHandler) Avatar(w http.ResponseWriter, r *http.Request) {
	participant, ok := ParticipantFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "not_in_game", "you are not in this game")
		return
	}
	if h.storage == nil || h.media == nil {
		Error(w, http.StatusServiceUnavailable, "storage_unavailable", "media storage is not available")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxAvatarBytes+4096)
	if err := r.ParseMultipartForm(maxAvatarBytes); err != nil {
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
	ext, ok := allowedAvatarTypes[contentType]
	if !ok {
		Error(w, http.StatusUnprocessableEntity, "unsupported_type", "only PNG, JPEG, WebP or GIF images are allowed")
		return
	}

	reader := io.MultiReader(bytes.NewReader(head), file)
	key := fmt.Sprintf("avatars/%s/%s%s", participant.RoomID, randomHex(8), ext)
	if err := h.storage.Upload(r.Context(), key, reader, header.Size, contentType); err != nil {
		Error(w, http.StatusInternalServerError, "upload_failed", "could not store the file")
		return
	}
	mediaID, err := h.media.Insert(r.Context(), nil, &participant.RoomID, media.PurposeAvatar, key, media.KindImage, contentType, header.Size)
	if err != nil {
		_ = h.storage.Delete(r.Context(), key)
		Error(w, http.StatusInternalServerError, "upload_failed", "could not register the file")
		return
	}
	if err := h.svc.SetAvatar(r.Context(), participant.ID, mediaID); err != nil {
		Error(w, http.StatusInternalServerError, "internal_error", "could not save avatar")
		return
	}
	JSON(w, http.StatusCreated, map[string]string{"id": mediaID, "url": h.media.URL(key)})
}

type createRoomRequest struct {
	QuizID string `json:"quiz_id"`
}

type joinRequest struct {
	Nickname string   `json:"nickname"`
	EmojiBG  []string `json:"emoji_bg"`
}

// List handles GET /api/v1/rooms (host) — the host's room history.
func (h *RoomHandler) List(w http.ResponseWriter, r *http.Request) {
	owner, ok := UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized", "not authenticated")
		return
	}
	list, err := h.svc.ListByHost(r.Context(), owner.ID)
	if err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"rooms": list})
}

// DeleteAll handles DELETE /api/v1/rooms (host) — clears the host's room history.
func (h *RoomHandler) DeleteAll(w http.ResponseWriter, r *http.Request) {
	owner, ok := UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized", "not authenticated")
		return
	}
	n, err := h.svc.DeleteAllByHost(r.Context(), owner.ID)
	if err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"deleted": n})
}

// Create handles POST /api/v1/rooms (host).
func (h *RoomHandler) Create(w http.ResponseWriter, r *http.Request) {
	owner, ok := UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized", "not authenticated")
		return
	}

	var req createRoomRequest
	if err := decodeJSON(r, &req); err != nil {
		Error(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON")
		return
	}

	room, err := h.svc.CreateRoom(r.Context(), owner.ID, req.QuizID)
	if err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusCreated, map[string]any{
		"room":      room,
		"join_path": "/r/" + room.Code,
	})
}

// HostView handles GET /api/v1/rooms/{code} (host).
func (h *RoomHandler) HostView(w http.ResponseWriter, r *http.Request) {
	owner, ok := UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized", "not authenticated")
		return
	}
	code := chi.URLParam(r, "code")

	hostRoom, err := h.svc.HostRoom(r.Context(), owner.ID, code)
	if err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, hostRoom)
}

type roomSelectRequest struct {
	QuestionID string `json:"question_id"`
}

type roomRoundRequest struct {
	Index int `json:"index"`
}

type roomThemeRequest struct {
	Theme string `json:"theme"`
}

type roomScoreRequest struct {
	ParticipantID string `json:"participant_id"`
	Score         int32  `json:"score"`
}

// Start handles POST /api/v1/rooms/{code}/start (host).
func (h *RoomHandler) Start(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	if err := h.hub.Start(r.Context(), room); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"status": rooms.StatusPlaying})
}

// Select handles POST /api/v1/rooms/{code}/select (host).
func (h *RoomHandler) Select(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	var req roomSelectRequest
	if !decode(w, r, &req) {
		return
	}
	if err := h.hub.Select(r.Context(), room, req.QuestionID); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Show handles POST /api/v1/rooms/{code}/show (host).
func (h *RoomHandler) Show(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	if err := h.hub.Show(r.Context(), room); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Reveal handles POST /api/v1/rooms/{code}/reveal (host).
func (h *RoomHandler) Reveal(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	if err := h.hub.Reveal(r.Context(), room); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Complete handles POST /api/v1/rooms/{code}/complete (host): reveal + auto-score.
func (h *RoomHandler) Complete(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	if err := h.hub.Complete(r.Context(), room); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Close handles POST /api/v1/rooms/{code}/close (host): hide the current question.
func (h *RoomHandler) Close(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	if err := h.hub.Close(r.Context(), room); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Skip handles POST /api/v1/rooms/{code}/skip (host).
func (h *RoomHandler) Skip(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	if err := h.hub.Skip(r.Context(), room); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Correct handles POST /api/v1/rooms/{code}/correct (host).
func (h *RoomHandler) Correct(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	if err := h.hub.Correct(r.Context(), room); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Wrong handles POST /api/v1/rooms/{code}/wrong (host).
func (h *RoomHandler) Wrong(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	if err := h.hub.Wrong(r.Context(), room); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Stop handles POST /api/v1/rooms/{code}/stop (host).
func (h *RoomHandler) Stop(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	if err := h.hub.Stop(r.Context(), room); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Resume handles POST /api/v1/rooms/{code}/resume (host).
func (h *RoomHandler) Resume(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	if err := h.hub.Resume(r.Context(), room); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// AcceptLate handles POST /api/v1/rooms/{code}/late-accept — let the player who
// pressed after the timer answer the question (host).
func (h *RoomHandler) AcceptLate(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	if err := h.hub.AcceptLateBuzz(r.Context(), room); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// DenyLate handles POST /api/v1/rooms/{code}/late-deny — dismiss the late press (host).
func (h *RoomHandler) DenyLate(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	if err := h.hub.DenyLateBuzz(r.Context(), room); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Replay handles POST /api/v1/rooms/{code}/replay — restart the question timer
// and play the question media again (host).
func (h *RoomHandler) Replay(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	if err := h.hub.ReplayQuestion(r.Context(), room); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// SetRound handles POST /api/v1/rooms/{code}/round (host).
func (h *RoomHandler) SetRound(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	var req roomRoundRequest
	if !decode(w, r, &req) {
		return
	}
	if err := h.hub.SetRound(r.Context(), room, req.Index); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// SetTheme handles POST /api/v1/rooms/{code}/theme (host).
func (h *RoomHandler) SetTheme(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	var req roomThemeRequest
	if !decode(w, r, &req) {
		return
	}
	if req.Theme != "" && req.Theme != "light" && req.Theme != "dark" {
		Error(w, http.StatusUnprocessableEntity, "validation_error", "theme must be light or dark")
		return
	}
	if err := h.hub.SetTheme(r.Context(), room, req.Theme); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// SetScore handles POST /api/v1/rooms/{code}/score (host) — set a player's points.
func (h *RoomHandler) SetScore(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	var req roomScoreRequest
	if !decode(w, r, &req) {
		return
	}
	if req.ParticipantID == "" {
		Error(w, http.StatusUnprocessableEntity, "validation_error", "participant_id is required")
		return
	}
	if err := h.hub.SetScore(r.Context(), room, req.ParticipantID, req.Score); err != nil {
		if errors.Is(err, rooms.ErrNotInGame) {
			Error(w, http.StatusNotFound, "participant_not_found", "participant not found")
			return
		}
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// End handles POST /api/v1/rooms/{code}/end (host).
func (h *RoomHandler) End(w http.ResponseWriter, r *http.Request) {
	room, ok := h.ownedRoom(w, r)
	if !ok {
		return
	}
	if err := h.hub.End(r.Context(), room); err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"status": rooms.StatusFinished})
}

func (h *RoomHandler) ownedRoom(w http.ResponseWriter, r *http.Request) (rooms.Room, bool) {
	owner, ok := UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized", "not authenticated")
		return rooms.Room{}, false
	}
	code := chi.URLParam(r, "code")

	room, err := h.svc.Room(r.Context(), code)
	if err != nil {
		writeRoomError(w, err)
		return rooms.Room{}, false
	}
	if room.HostID != owner.ID {
		Error(w, http.StatusNotFound, "room_not_found", "room not found")
		return rooms.Room{}, false
	}
	return room, true
}

// Info handles GET /r/{code}/info — the public join-page summary.
func (h *RoomHandler) Info(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	info, err := h.svc.RoomInfo(r.Context(), code)
	if err != nil {
		writeRoomError(w, err)
		return
	}
	JSON(w, http.StatusOK, info)
}

// Join handles POST /r/{code}/join — registers a participant and sets the room cookie.
func (h *RoomHandler) Join(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	var req joinRequest
	if err := decodeJSON(r, &req); err != nil {
		Error(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON")
		return
	}

	room, participant, token, err := h.svc.Join(r.Context(), code, req.Nickname, req.EmojiBG)
	if err != nil {
		writeRoomError(w, err)
		return
	}

	// notify the hub so the host sees the new participant immediately
	if err := h.hub.Notify(r.Context(), room); err != nil {
		h.hub.LogError("notify join", err)
	}

	auth.SetParticipantCookie(w, room.ID, room.Code, token, auth.ParticipantTokenTTL, h.secure)
	JSON(w, http.StatusCreated, map[string]any{
		"participant": participant,
		"room_status": room.Status,
	})
}

// Me handles GET /r/{code}/me — the participant state for the room cookie.
func (h *RoomHandler) Me(w http.ResponseWriter, r *http.Request) {
	participant, ok := ParticipantFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "not_in_game", "you are not in this game")
		return
	}
	room, _ := RoomFromContext(r.Context())

	JSON(w, http.StatusOK, map[string]any{
		"participant": participant,
		"room_status": room.Status,
	})
}

type participantEmojiRequest struct {
	EmojiBG []string `json:"emoji_bg"`
}

// UpdateEmojis handles PUT /r/{code}/emoji — the player's card background
// (up to 3 Unicode emojis). The update is broadcast so every screen renders
// the right pattern when this player answers.
func (h *RoomHandler) UpdateEmojis(w http.ResponseWriter, r *http.Request) {
	participant, ok := ParticipantFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "not_in_game", "you are not in this game")
		return
	}
	room, ok := RoomFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "not_in_game", "you are not in this game")
		return
	}

	var req participantEmojiRequest
	if !decode(w, r, &req) {
		return
	}

	emojis, err := h.svc.SetEmojis(r.Context(), participant.ID, room.ID, req.EmojiBG)
	if err != nil {
		writeRoomError(w, err)
		return
	}
	participant.Emojis = emojis

	if err := h.hub.Notify(r.Context(), room); err != nil {
		h.hub.LogError("notify emoji", err)
	}

	JSON(w, http.StatusOK, map[string]any{"participant": participant})
}

// RequireParticipant authenticates a participant from the per-room cookie.
func RequireParticipant(svc *rooms.Service, secret []byte) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			code := chi.URLParam(r, "code")

			room, err := svc.Room(r.Context(), code)
			if err != nil {
				writeRoomError(w, err)
				return
			}

			cookie, err := r.Cookie(auth.ParticipantCookieName(room.ID))
			if err != nil || cookie.Value == "" {
				Error(w, http.StatusUnauthorized, "not_in_game", "you are not in this game")
				return
			}

			authedRoom, participant, err := svc.Authenticate(r.Context(), code, cookie.Value)
			if err != nil {
				writeRoomError(w, err)
				return
			}

			ctx := context.WithValue(r.Context(), roomCtxKey, authedRoom)
			ctx = context.WithValue(ctx, participantCtxKey, participant)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

type roomCtxKeyType string

const (
	roomCtxKey        roomCtxKeyType = "httpx.room"
	participantCtxKey roomCtxKeyType = "httpx.participant"
)

// RoomFromContext returns the authenticated room stored by RequireParticipant.
func RoomFromContext(ctx context.Context) (rooms.Room, bool) {
	room, ok := ctx.Value(roomCtxKey).(rooms.Room)
	return room, ok
}

// ParticipantFromContext returns the authenticated participant stored by RequireParticipant.
func ParticipantFromContext(ctx context.Context) (rooms.Participant, bool) {
	p, ok := ctx.Value(participantCtxKey).(rooms.Participant)
	return p, ok
}

func writeRoomError(w http.ResponseWriter, err error) {
	var ve *rooms.ValidationError
	switch {
	case errors.As(err, &ve):
		Error(w, http.StatusUnprocessableEntity, "validation_error", ve.Message)
	case errors.Is(err, rooms.ErrRoomNotFound):
		Error(w, http.StatusNotFound, "room_not_found", "room not found")
	case errors.Is(err, rooms.ErrQuizNotFound):
		Error(w, http.StatusNotFound, "quiz_not_found", "quiz not found")
	case errors.Is(err, rooms.ErrRoomFinished):
		Error(w, http.StatusConflict, "room_finished", "this game has ended")
	case errors.Is(err, rooms.ErrNotInGame):
		Error(w, http.StatusUnauthorized, "not_in_game", "you are not in this game")
	default:
		Error(w, http.StatusInternalServerError, "internal_error", "internal error")
	}
}
