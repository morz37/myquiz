-- +goose Up
CREATE TABLE rooms (
    id                     TEXT PRIMARY KEY,
    code                   TEXT NOT NULL,
    quiz_id                TEXT NOT NULL REFERENCES quizzes(id) ON DELETE CASCADE,
    host_id                TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status                 TEXT NOT NULL DEFAULT 'lobby' CHECK (status IN ('lobby', 'playing', 'finished')),
    current_question_index INTEGER NOT NULL DEFAULT -1,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at             TIMESTAMPTZ,
    ended_at               TIMESTAMPTZ
);

CREATE UNIQUE INDEX rooms_code_uniq ON rooms (code);
CREATE INDEX rooms_host_id_idx ON rooms (host_id);

CREATE TABLE participants (
    id           TEXT PRIMARY KEY,
    room_id      TEXT NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
    nickname     TEXT NOT NULL,
    score        INTEGER NOT NULL DEFAULT 0,
    joined_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX participants_room_id_idx ON participants (room_id);

CREATE TABLE answers (
    id             TEXT PRIMARY KEY,
    participant_id TEXT NOT NULL REFERENCES participants(id) ON DELETE CASCADE,
    question_id    TEXT NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    payload        JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_correct     BOOLEAN NOT NULL DEFAULT false,
    time_ms        INTEGER NOT NULL DEFAULT 0,
    score          INTEGER NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX answers_participant_id_idx ON answers (participant_id);
CREATE INDEX answers_question_id_idx ON answers (question_id);

-- +goose Down
DROP TABLE answers;
DROP TABLE participants;
DROP TABLE rooms;
