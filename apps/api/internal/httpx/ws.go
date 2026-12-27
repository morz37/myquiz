package httpx

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"myquiz/internal/game"
	"myquiz/internal/rooms"
)

// WSHandler upgrades requests to websocket connections for host and participants.
type WSHandler struct {
	hub   *game.Hub
	rooms *rooms.Service
}

// NewWSHandler builds a websocket handler.
func NewWSHandler(hub *game.Hub, roomsSvc *rooms.Service) *WSHandler {
	return &WSHandler{hub: hub, rooms: roomsSvc}
}

// Participant handles GET /r/{code}/ws.
func (h *WSHandler) Participant(w http.ResponseWriter, r *http.Request) {
	room, ok := RoomFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "not_in_game", "you are not in this game")
		return
	}
	participant, ok := ParticipantFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "not_in_game", "you are not in this game")
		return
	}

	if err := h.hub.Serve(r.Context(), w, r, room, game.Identity{
		ParticipantID: participant.ID,
		Nickname:      participant.Nickname,
	}); err != nil {
		h.hub.LogError("participant ws", err)
	}
}

// Host handles GET /api/v1/rooms/{code}/ws.
func (h *WSHandler) Host(w http.ResponseWriter, r *http.Request) {
	owner, ok := UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized", "not authenticated")
		return
	}
	code := chi.URLParam(r, "code")

	room, err := h.rooms.Room(r.Context(), code)
	if err != nil {
		writeRoomError(w, err)
		return
	}
	if room.HostID != owner.ID {
		Error(w, http.StatusNotFound, "room_not_found", "room not found")
		return
	}

	if err := h.hub.Serve(r.Context(), w, r, room, game.Identity{IsHost: true}); err != nil {
		h.hub.LogError("host ws", err)
	}
}
