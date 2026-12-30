package db

import (
	"context"
	"database/sql"
	"strings"
)

// DB wraps *sql.DB and exposes pgx-style, context-first query helpers so the
// stores keep a single call convention (Query/QueryRow/Exec).
type DB struct {
	*sql.DB
}

// Query runs a query returning rows.
func (d *DB) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return d.DB.QueryContext(ctx, query, args...)
}

// QueryRow runs a query expected to return at most one row.
func (d *DB) QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return d.DB.QueryRowContext(ctx, query, args...)
}

// Exec runs a statement that returns no rows.
func (d *DB) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return d.DB.ExecContext(ctx, query, args...)
}

// Row is satisfied by both *sql.Row and *sql.Rows.
type Row interface {
	Scan(dest ...any) error
}

// DBTX is the query surface shared by *DB and any transaction wrapper.
type DBTX interface {
	Exec(ctx context.Context, query string, args ...any) (sql.Result, error)
	Query(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRow(ctx context.Context, query string, args ...any) *sql.Row
}

// Affected returns the number of rows changed by an exec, ignoring the error
// (SQLite always reports it for mutating statements).
func Affected(res sql.Result) int64 {
	n, _ := res.RowsAffected()
	return n
}

// IsUniqueViolation reports whether err is a SQLite uniqueness or primary-key
// constraint violation.
func IsUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") ||
		strings.Contains(msg, "constraint failed: PRIMARY KEY")
}
