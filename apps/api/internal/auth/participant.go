package auth

import (
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ParticipantTokenTTL is the lifetime of a participant session token.
const ParticipantTokenTTL = 2 * time.Hour

// ParticipantCookieName is the per-room participant cookie name.
func ParticipantCookieName(roomID string) string {
	return "p_session_" + roomID
}

// ParticipantClaims are the claims carried by a participant token.
type ParticipantClaims struct {
	ParticipantID string
	RoomID        string
	Nickname      string
}

// IssueParticipantToken signs a participant JWT bound to a room.
func IssueParticipantToken(participantID, roomID, nickname string, secret []byte, ttl time.Duration) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":  participantID,
		"room": roomID,
		"nick": nickname,
		"iat":  now.Unix(),
		"exp":  now.Add(ttl).Unix(),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(secret)
}

// ParseParticipantToken validates the token and returns its claims.
func ParseParticipantToken(tokenStr string, secret []byte) (ParticipantClaims, error) {
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrInvalidToken
		}
		return secret, nil
	})
	if err != nil {
		return ParticipantClaims{}, err
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok || !token.Valid {
		return ParticipantClaims{}, ErrInvalidToken
	}

	participantID, _ := claims["sub"].(string)
	roomID, _ := claims["room"].(string)
	nickname, _ := claims["nick"].(string)
	if participantID == "" || roomID == "" {
		return ParticipantClaims{}, ErrInvalidToken
	}

	return ParticipantClaims{
		ParticipantID: participantID,
		RoomID:        roomID,
		Nickname:      nickname,
	}, nil
}

// ParticipantCookiePath is the path prefix the participant cookie is scoped to.
// The participant API lives under /api/v1/r/{code}, so the cookie must cover
// that path (not the /r/{code} page URL) or the browser never sends it.
func ParticipantCookiePath(code string) string {
	return "/api/v1/r/" + code
}

// SetParticipantCookie writes the participant cookie scoped to the room's API.
func SetParticipantCookie(w http.ResponseWriter, roomID, code, token string, ttl time.Duration, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     ParticipantCookieName(roomID),
		Value:    token,
		Path:     ParticipantCookiePath(code),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(ttl),
		MaxAge:   int(ttl.Seconds()),
	})
}

// ClearParticipantCookie deletes the participant cookie for a room.
func ClearParticipantCookie(w http.ResponseWriter, roomID, code string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     ParticipantCookieName(roomID),
		Value:    "",
		Path:     ParticipantCookiePath(code),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
	})
}
