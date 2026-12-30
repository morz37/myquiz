package db

import (
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaSQL string

// Open opens (creating the file and parent directory if needed) the local
// SQLite database at path, applies connection pragmas and ensures the schema
// exists. The returned *DB is safe for concurrent use.
func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}

	dsn := fmt.Sprintf(
		"file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)",
		path,
	)
	sqldb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	// A small pool lets reads proceed in parallel (WAL) while writes serialize;
	// busy_timeout absorbs writer contention on this single-host desktop app.
	sqldb.SetMaxOpenConns(4)
	sqldb.SetMaxIdleConns(4)

	if err := sqldb.Ping(); err != nil {
		_ = sqldb.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	if _, err := sqldb.Exec(schemaSQL); err != nil {
		_ = sqldb.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	if err := migrate(sqldb); err != nil {
		_ = sqldb.Close()
		return nil, fmt.Errorf("migrate schema: %w", err)
	}

	return &DB{DB: sqldb}, nil
}

// columnMigrations are columns introduced after the initial schema. CREATE
// TABLE IF NOT EXISTS does not alter existing tables, so each is added
// idempotently to keep databases created by older versions working.
var columnMigrations = []struct{ table, column, ddl string }{
	{"quizzes", "correct_sound_media_id", "correct_sound_media_id TEXT REFERENCES media_objects(id) ON DELETE SET NULL"},
	{"quizzes", "wrong_sound_media_id", "wrong_sound_media_id TEXT REFERENCES media_objects(id) ON DELETE SET NULL"},
	{"users", "username", "username TEXT NOT NULL DEFAULT ''"},
	{"participants", "emoji_bg", "emoji_bg TEXT NOT NULL DEFAULT '[]'"},
}

// postMigrations run after the columns above exist. They are idempotent and
// ordered: backfill legacy data, then swap the account identity index.
var postMigrations = []string{
	"UPDATE users SET username = lower(email) WHERE username = '' AND email <> ''",
	"DROP INDEX IF EXISTS users_email_lower_uniq",
	"CREATE UNIQUE INDEX IF NOT EXISTS users_username_lower_uniq ON users (lower(username))",
	"CREATE INDEX IF NOT EXISTS quizzes_correct_sound_media_id_idx ON quizzes (correct_sound_media_id)",
	"CREATE INDEX IF NOT EXISTS quizzes_wrong_sound_media_id_idx ON quizzes (wrong_sound_media_id)",
}

// migrate adds any columns and indexes that are missing from the connected
// database.
func migrate(d *sql.DB) error {
	for _, m := range columnMigrations {
		exists, err := columnExists(d, m.table, m.column)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := d.Exec("ALTER TABLE " + m.table + " ADD COLUMN " + m.ddl); err != nil {
			return fmt.Errorf("add %s.%s: %w", m.table, m.column, err)
		}
	}
	for _, stmt := range postMigrations {
		if _, err := d.Exec(stmt); err != nil {
			return fmt.Errorf("migrate: %w (%s)", err, stmt)
		}
	}
	return nil
}

// columnExists reports whether a table already has the given column.
func columnExists(d *sql.DB, table, column string) (bool, error) {
	rows, err := d.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			cid     int
			name    string
			ctype   string
			notnull int
			dflt    sql.NullString
			pk      int
		)
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}
