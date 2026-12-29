package users

import (
	"context"

	sq "github.com/Masterminds/squirrel"

	"myquiz/internal/db"
)

// psql builds question-mark placeholder statements for SQLite.
var psql = sq.StatementBuilder.PlaceholderFormat(sq.Question)

const userColumns = "id, username, password_hash, display_name, created_at, updated_at"

// Store provides user persistence using squirrel-generated SQL.
type Store struct {
	pool *db.DB
}

// NewStore builds a user store.
func NewStore(pool *db.DB) *Store {
	return &Store{pool: pool}
}

// CreateUser inserts a host account and returns the stored row.
func (s *Store) CreateUser(ctx context.Context, id, username, passwordHash, displayName string) (User, error) {
	query, args, err := psql.
		Insert("users").
		Columns("id", "username", "password_hash", "display_name", "email").
		Values(id, username, passwordHash, displayName, "").
		Suffix("RETURNING " + userColumns).
		ToSql()
	if err != nil {
		return User{}, err
	}

	return scanUser(s.pool.QueryRow(ctx, query, args...))
}

// GetUserByUsername loads a host account by case-insensitive username.
func (s *Store) GetUserByUsername(ctx context.Context, username string) (User, error) {
	query, args, err := psql.
		Select(userColumns).
		From("users").
		Where("lower(username) = lower(?)", username).
		ToSql()
	if err != nil {
		return User{}, err
	}

	return scanUser(s.pool.QueryRow(ctx, query, args...))
}

// GetUserByID loads a host account by id.
func (s *Store) GetUserByID(ctx context.Context, id string) (User, error) {
	query, args, err := psql.
		Select(userColumns).
		From("users").
		Where("id = ?", id).
		ToSql()
	if err != nil {
		return User{}, err
	}

	return scanUser(s.pool.QueryRow(ctx, query, args...))
}

// UpdateProfile updates a host's display name and optionally password.
func (s *Store) UpdateProfile(ctx context.Context, id, displayName string, passwordHash *string) (User, error) {
	b := psql.
		Update("users").
		Set("display_name", displayName).
		Set("updated_at", sq.Expr("CURRENT_TIMESTAMP")).
		Where("id = ?", id)
	if passwordHash != nil {
		b = b.Set("password_hash", *passwordHash)
	}
	query, args, err := b.Suffix("RETURNING " + userColumns).ToSql()
	if err != nil {
		return User{}, err
	}
	return scanUser(s.pool.QueryRow(ctx, query, args...))
}

func scanUser(row db.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.DisplayName, &u.CreatedAt, &u.UpdatedAt)
	return u, err
}
