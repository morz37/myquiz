package users

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"myquiz/internal/auth"
	"myquiz/internal/db"
)

// Sentinel errors returned by the service.
var (
	ErrUsernameTaken      = errors.New("username already taken")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUserNotFound       = errors.New("user not found")
)

// Service implements host account operations on top of the user store.
type Service struct {
	store    *Store
	secret   []byte
	tokenTTL time.Duration
}

// NewService builds a users service.
func NewService(store *Store, secret []byte, tokenTTL time.Duration) *Service {
	return &Service{store: store, secret: secret, tokenTTL: tokenTTL}
}

// Register creates a host account and returns it along with a fresh session token.
func (s *Service) Register(ctx context.Context, username, password, displayName string) (User, string, error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return User{}, "", fmt.Errorf("hash password: %w", err)
	}

	name := NormalizeUsername(username)
	display := strings.TrimSpace(displayName)
	if display == "" {
		display = name
	}

	user, err := s.store.CreateUser(ctx, uuid.NewString(), name, hash, display)
	if err != nil {
		if isUniqueViolation(err) {
			return User{}, "", ErrUsernameTaken
		}
		return User{}, "", fmt.Errorf("create user: %w", err)
	}

	token, err := s.issue(user.ID)
	if err != nil {
		return User{}, "", err
	}
	return user, token, nil
}

// Login verifies credentials and returns the user plus a fresh session token.
func (s *Service) Login(ctx context.Context, username, password string) (User, string, error) {
	user, err := s.store.GetUserByUsername(ctx, NormalizeUsername(username))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, "", ErrInvalidCredentials
		}
		return User{}, "", fmt.Errorf("get user by username: %w", err)
	}

	ok, err := auth.VerifyPassword(user.PasswordHash, password)
	if err != nil {
		return User{}, "", fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return User{}, "", ErrInvalidCredentials
	}

	token, err := s.issue(user.ID)
	if err != nil {
		return User{}, "", err
	}
	return user, token, nil
}

// ResetPassword sets a new password for the account with the given username.
func (s *Service) ResetPassword(ctx context.Context, username, newPassword string) error {
	user, err := s.store.GetUserByUsername(ctx, NormalizeUsername(username))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUserNotFound
		}
		return fmt.Errorf("get user by username: %w", err)
	}

	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	if _, err := s.store.UpdateProfile(ctx, user.ID, user.DisplayName, &hash); err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	return nil
}

// ByID loads a host user by id.
func (s *Service) ByID(ctx context.Context, id string) (User, error) {
	return s.store.GetUserByID(ctx, id)
}

// UpdateProfile updates a host's display name and (optionally) password.
func (s *Service) UpdateProfile(ctx context.Context, userID, displayName, newPassword string) (User, error) {
	var hashPtr *string
	if newPassword != "" {
		hash, err := auth.HashPassword(newPassword)
		if err != nil {
			return User{}, fmt.Errorf("hash password: %w", err)
		}
		hashPtr = &hash
	}
	return s.store.UpdateProfile(ctx, userID, strings.TrimSpace(displayName), hashPtr)
}

func (s *Service) issue(userID string) (string, error) {
	return auth.IssueHostToken(userID, s.secret, s.tokenTTL)
}

// NormalizeUsername trims a username for storage and lookup. Matching is
// case-insensitive (see the lower(username) unique index).
func NormalizeUsername(username string) string {
	return strings.TrimSpace(username)
}

func isUniqueViolation(err error) bool {
	return db.IsUniqueViolation(err)
}
