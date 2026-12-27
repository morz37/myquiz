package users

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"myquiz/internal/auth"
)

// Sentinel errors returned by the service.
var (
	ErrEmailTaken         = errors.New("email already taken")
	ErrInvalidCredentials = errors.New("invalid credentials")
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
func (s *Service) Register(ctx context.Context, email, password, displayName string) (User, string, error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return User{}, "", fmt.Errorf("hash password: %w", err)
	}

	user, err := s.store.CreateUser(ctx, uuid.NewString(), NormalizeEmail(email), hash, strings.TrimSpace(displayName))
	if err != nil {
		if isUniqueViolation(err) {
			return User{}, "", ErrEmailTaken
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
func (s *Service) Login(ctx context.Context, email, password string) (User, string, error) {
	user, err := s.store.GetUserByEmail(ctx, NormalizeEmail(email))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, "", ErrInvalidCredentials
		}
		return User{}, "", fmt.Errorf("get user by email: %w", err)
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

// NormalizeEmail lowercases and trims an email for storage and lookup.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}
