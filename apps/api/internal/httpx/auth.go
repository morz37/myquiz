package httpx

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"myquiz/internal/auth"
	"myquiz/internal/users"
)

// minPasswordLen is the shortest accepted host password.
const minPasswordLen = 4

// AuthHandler exposes host authentication endpoints.
type AuthHandler struct {
	svc    *users.Service
	secure bool
}

// NewAuthHandler builds an auth handler.
func NewAuthHandler(svc *users.Service, secure bool) *AuthHandler {
	return &AuthHandler{svc: svc, secure: secure}
}

type registerRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type resetPasswordRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type userResponse struct {
	ID          string    `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	CreatedAt   time.Time `json:"created_at"`
}

func newUserResponse(u users.User) userResponse {
	return userResponse{
		ID:          u.ID,
		Username:    u.Username,
		DisplayName: u.DisplayName,
		CreatedAt:   u.CreatedAt,
	}
}

// Register handles POST /api/v1/auth/register.
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := decodeJSON(r, &req); err != nil {
		Error(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON")
		return
	}

	username := users.NormalizeUsername(req.Username)
	if username == "" {
		Error(w, http.StatusUnprocessableEntity, "invalid_username", "укажите ник")
		return
	}
	if utf8.RuneCountInString(username) > 50 {
		Error(w, http.StatusUnprocessableEntity, "invalid_username", "ник не длиннее 50 символов")
		return
	}
	if len(req.Password) < minPasswordLen {
		Error(w, http.StatusUnprocessableEntity, "weak_password", "пароль не короче 4 символов")
		return
	}

	user, token, err := h.svc.Register(r.Context(), username, req.Password, username)
	if err != nil {
		if errors.Is(err, users.ErrUsernameTaken) {
			Error(w, http.StatusConflict, "username_taken", "такой ник уже занят")
			return
		}
		Error(w, http.StatusInternalServerError, "internal_error", "could not create account")
		return
	}

	auth.SetHostCookie(w, token, auth.HostTokenTTL, h.secure)
	JSON(w, http.StatusCreated, newUserResponse(user))
}

// Login handles POST /api/v1/auth/login.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		Error(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON")
		return
	}

	user, token, err := h.svc.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		if errors.Is(err, users.ErrInvalidCredentials) {
			Error(w, http.StatusUnauthorized, "invalid_credentials", "ник или пароль неверны")
			return
		}
		Error(w, http.StatusInternalServerError, "internal_error", "could not log in")
		return
	}

	auth.SetHostCookie(w, token, auth.HostTokenTTL, h.secure)
	JSON(w, http.StatusOK, newUserResponse(user))
}

// ResetPassword handles POST /api/v1/auth/reset-password — set a new password
// for the account with the given nickname (no email step).
func (h *AuthHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetPasswordRequest
	if err := decodeJSON(r, &req); err != nil {
		Error(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON")
		return
	}

	username := users.NormalizeUsername(req.Username)
	if username == "" {
		Error(w, http.StatusUnprocessableEntity, "invalid_username", "укажите ник")
		return
	}
	if len(req.Password) < minPasswordLen {
		Error(w, http.StatusUnprocessableEntity, "weak_password", "пароль не короче 4 символов")
		return
	}

	if err := h.svc.ResetPassword(r.Context(), username, req.Password); err != nil {
		if errors.Is(err, users.ErrUserNotFound) {
			Error(w, http.StatusNotFound, "user_not_found", "ник не найден")
			return
		}
		Error(w, http.StatusInternalServerError, "internal_error", "could not reset password")
		return
	}
	JSON(w, http.StatusNoContent, nil)
}

// Logout handles POST /api/v1/auth/logout.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	auth.ClearHostCookie(w, h.secure)
	JSON(w, http.StatusNoContent, nil)
}

// Me handles GET /api/v1/me for the authenticated host.
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	user, ok := UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized", "not authenticated")
		return
	}
	JSON(w, http.StatusOK, newUserResponse(user))
}

type updateMeRequest struct {
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
}

// UpdateMe handles PUT /api/v1/me — update the host's display name and (optionally) password.
func (h *AuthHandler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	user, ok := UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized", "not authenticated")
		return
	}

	var req updateMeRequest
	if err := decodeJSON(r, &req); err != nil {
		Error(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON")
		return
	}

	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		Error(w, http.StatusUnprocessableEntity, "invalid_display_name", "display name is required")
		return
	}
	if req.Password != "" && len(req.Password) < minPasswordLen {
		Error(w, http.StatusUnprocessableEntity, "weak_password", "пароль не короче 4 символов")
		return
	}

	updated, err := h.svc.UpdateProfile(r.Context(), user.ID, displayName, req.Password)
	if err != nil {
		Error(w, http.StatusInternalServerError, "internal_error", "could not update profile")
		return
	}
	JSON(w, http.StatusOK, newUserResponse(updated))
}

// RequireHost authenticates a host request from the host_session cookie.
func RequireHost(svc *users.Service, secret []byte) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(auth.HostCookieName)
			if err != nil || cookie.Value == "" {
				Error(w, http.StatusUnauthorized, "unauthorized", "not authenticated")
				return
			}

			userID, err := auth.ParseHostToken(cookie.Value, secret)
			if err != nil {
				Error(w, http.StatusUnauthorized, "unauthorized", "invalid session")
				return
			}

			user, err := svc.ByID(r.Context(), userID)
			if err != nil {
				Error(w, http.StatusUnauthorized, "unauthorized", "session user not found")
				return
			}

			ctx := context.WithValue(r.Context(), userCtxKey, user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

type ctxKey string

const userCtxKey ctxKey = "httpx.user"

// UserFromContext returns the authenticated host stored by RequireHost.
func UserFromContext(ctx context.Context) (users.User, bool) {
	u, ok := ctx.Value(userCtxKey).(users.User)
	return u, ok
}
