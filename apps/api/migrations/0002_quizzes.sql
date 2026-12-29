-- +goose Up
CREATE TABLE quizzes (
    id                  TEXT PRIMARY KEY,
    owner_id            TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title               TEXT NOT NULL,
    description         TEXT NOT NULL DEFAULT '',
    default_time_limit_s INTEGER NOT NULL DEFAULT 20,
    default_points      INTEGER NOT NULL DEFAULT 1000,
    shuffle_questions   BOOLEAN NOT NULL DEFAULT false,
    shuffle_options     BOOLEAN NOT NULL DEFAULT false,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX quizzes_owner_id_idx ON quizzes (owner_id);

CREATE TABLE questions (
    id           TEXT PRIMARY KEY,
    quiz_id      TEXT NOT NULL REFERENCES quizzes(id) ON DELETE CASCADE,
    type         TEXT NOT NULL CHECK (type IN ('single_choice', 'true_false')),
    text         TEXT NOT NULL,
    time_limit_s INTEGER NOT NULL DEFAULT 20,
    points       INTEGER NOT NULL DEFAULT 1000,
    position     INTEGER NOT NULL,
    media_url    TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX questions_quiz_id_position_idx ON questions (quiz_id, position);

CREATE TABLE options (
    id          TEXT PRIMARY KEY,
    question_id TEXT NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    text        TEXT NOT NULL,
    is_correct  BOOLEAN NOT NULL DEFAULT false,
    position    INTEGER NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX options_question_id_position_idx ON options (question_id, position);

-- +goose Down
DROP TABLE options;
DROP TABLE questions;
DROP TABLE quizzes;
