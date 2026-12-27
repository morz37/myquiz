package users

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// psql builds dollar-placeholder statements for PostgreSQL.
var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

const userColumns = "id, email, password_hash, display_name, created_at, updated_at"

// Store provides user persistence using squirrel-generated SQL.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore builds a user store.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// CreateUser inserts a host account and returns the stored row.
func (s *Store) CreateUser(ctx context.Context, id, email, passwordHash, displayName string) (User, error) {
	query, args, err := psql.
		Insert("users").
		Columns("id", "email", "password_hash", "display_name").
		Values(id, email, passwordHash, displayName).
		Suffix("RETURNING " + userColumns).
		ToSql()
	if err != nil {
		return User{}, err
	}

	return scanUser(s.pool.QueryRow(ctx, query, args...))
}

// GetUserByEmail loads a host account by case-insensitive email.
func (s *Store) GetUserByEmail(ctx context.Context, email string) (User, error) {
	query, args, err := psql.
		Select(userColumns).
		From("users").
		Where("lower(email) = lower(?)", email).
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
		Set("updated_at", sq.Expr("now()")).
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

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName, &u.CreatedAt, &u.UpdatedAt)
	return u, err
}
