-- +goose Up
-- Remove the previous topics/options model.
DROP TABLE IF EXISTS answers;
DROP TABLE IF EXISTS options;
DROP TABLE IF EXISTS questions;
DROP TABLE IF EXISTS topics;

CREATE TABLE rounds (
    id                   TEXT PRIMARY KEY,
    quiz_id              TEXT NOT NULL REFERENCES quizzes(id) ON DELETE CASCADE,
    title                TEXT NOT NULL,
    host_comment         TEXT NOT NULL DEFAULT '',
    negative_on_wrong    BOOLEAN NOT NULL DEFAULT true,
    answer_mode          TEXT NOT NULL DEFAULT 'voice' CHECK (answer_mode IN ('voice', 'text')),
    first_value          INTEGER NOT NULL DEFAULT 100,
    timer_enabled        BOOLEAN NOT NULL DEFAULT false,
    question_display     TEXT NOT NULL DEFAULT 'text' CHECK (question_display IN ('text', 'category_value')),
    host_picks_responder BOOLEAN NOT NULL DEFAULT false,
    position             INTEGER NOT NULL,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX rounds_quiz_id_position_idx ON rounds (quiz_id, position);

CREATE TABLE categories (
    id           TEXT PRIMARY KEY,
    round_id     TEXT NOT NULL REFERENCES rounds(id) ON DELETE CASCADE,
    title        TEXT NOT NULL,
    host_comment TEXT NOT NULL DEFAULT '',
    position     INTEGER NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX categories_round_id_position_idx ON categories (round_id, position);

CREATE TABLE questions (
    id                 TEXT PRIMARY KEY,
    category_id        TEXT NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    value              INTEGER NOT NULL DEFAULT 100,
    question_text      TEXT NOT NULL DEFAULT '',
    answer_text        TEXT NOT NULL DEFAULT '',
    question_media_url TEXT,
    answer_media_url   TEXT,
    position           INTEGER NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX questions_category_id_position_idx ON questions (category_id, position);

ALTER TABLE rooms ADD COLUMN round_index INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE rooms DROP COLUMN round_index;
DROP TABLE questions;
DROP TABLE categories;
DROP TABLE rounds;
