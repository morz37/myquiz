package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"myquiz/internal/auth"
	"myquiz/internal/users"
)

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
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResponse struct {
	ID          string    `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	CreatedAt   time.Time `json:"created_at"`
}

func newUserResponse(u users.User) userResponse {
	return userResponse{
		ID:          u.ID,
		Email:       u.Email,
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

	email := users.NormalizeEmail(req.Email)
	displayName := strings.TrimSpace(req.DisplayName)

	if !validEmail(email) {
		Error(w, http.StatusUnprocessableEntity, "invalid_email", "a valid email is required")
		return
	}
	if len(req.Password) < 8 {
		Error(w, http.StatusUnprocessableEntity, "weak_password", "password must be at least 8 characters")
		return
	}
	if displayName == "" {
		Error(w, http.StatusUnprocessableEntity, "invalid_display_name", "display name is required")
		return
	}

	user, token, err := h.svc.Register(r.Context(), email, req.Password, displayName)
	if err != nil {
		if errors.Is(err, users.ErrEmailTaken) {
			Error(w, http.StatusConflict, "email_taken", "this email is already registered")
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

	user, token, err := h.svc.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, users.ErrInvalidCredentials) {
			Error(w, http.StatusUnauthorized, "invalid_credentials", "email or password is incorrect")
			return
		}
		Error(w, http.StatusInternalServerError, "internal_error", "could not log in")
		return
	}

	auth.SetHostCookie(w, token, auth.HostTokenTTL, h.secure)
	JSON(w, http.StatusOK, newUserResponse(user))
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
	if req.Password != "" && len(req.Password) < 8 {
		Error(w, http.StatusUnprocessableEntity, "weak_password", "password must be at least 8 characters")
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

func validEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email
}
