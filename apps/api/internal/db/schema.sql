-- SQLite schema for the local desktop build of myquiz.
-- Applied idempotently at startup; there is no external migration tool.

CREATE TABLE IF NOT EXISTS users (
    id            TEXT PRIMARY KEY,
    username      TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    display_name  TEXT NOT NULL,
    -- Legacy column kept for databases created before username-based login.
    email         TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS quizzes (
    id                   TEXT PRIMARY KEY,
    owner_id             TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title                TEXT NOT NULL,
    description          TEXT NOT NULL DEFAULT '',
    default_time_limit_s INTEGER NOT NULL DEFAULT 20,
    answer_time_limit_s  INTEGER NOT NULL DEFAULT 0,
    default_points       INTEGER NOT NULL DEFAULT 1000,
    show_scores          BOOLEAN NOT NULL DEFAULT 1,
    correct_sound_media_id TEXT REFERENCES media_objects(id) ON DELETE SET NULL,
    wrong_sound_media_id   TEXT REFERENCES media_objects(id) ON DELETE SET NULL,
    created_at           TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at           TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS quizzes_owner_id_idx ON quizzes (owner_id);

CREATE TABLE IF NOT EXISTS rounds (
    id                   TEXT PRIMARY KEY,
    quiz_id              TEXT NOT NULL REFERENCES quizzes(id) ON DELETE CASCADE,
    type                 TEXT NOT NULL DEFAULT 'svoya' CHECK (type IN ('svoya', 'choice', 'text')),
    title                TEXT NOT NULL,
    host_comment         TEXT NOT NULL DEFAULT '',
    negative_on_wrong    BOOLEAN NOT NULL DEFAULT 1,
    answer_mode          TEXT NOT NULL DEFAULT 'voice' CHECK (answer_mode IN ('voice', 'text')),
    first_value          INTEGER NOT NULL DEFAULT 100,
    value_step           INTEGER NOT NULL DEFAULT 100,
    column_count         INTEGER NOT NULL DEFAULT 5,
    timer_enabled        BOOLEAN NOT NULL DEFAULT 0,
    question_display     TEXT NOT NULL DEFAULT 'text' CHECK (question_display IN ('text', 'category_value')),
    host_picks_responder BOOLEAN NOT NULL DEFAULT 0,
    position             INTEGER NOT NULL,
    created_at           TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at           TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS rounds_quiz_id_position_idx ON rounds (quiz_id, position);

CREATE TABLE IF NOT EXISTS categories (
    id           TEXT PRIMARY KEY,
    round_id     TEXT NOT NULL REFERENCES rounds(id) ON DELETE CASCADE,
    title        TEXT NOT NULL,
    host_comment TEXT NOT NULL DEFAULT '',
    position     INTEGER NOT NULL,
    created_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS categories_round_id_position_idx ON categories (round_id, position);

CREATE TABLE IF NOT EXISTS questions (
    id                 TEXT PRIMARY KEY,
    category_id        TEXT NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    column_index       INTEGER NOT NULL DEFAULT 0,
    question_text      TEXT NOT NULL DEFAULT '',
    answer_text        TEXT NOT NULL DEFAULT '',
    question_media_id  TEXT REFERENCES media_objects(id) ON DELETE SET NULL,
    answer_media_id    TEXT REFERENCES media_objects(id) ON DELETE SET NULL,
    options            TEXT NOT NULL DEFAULT '[]',
    position           INTEGER NOT NULL,
    created_at         TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at         TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS questions_category_id_position_idx ON questions (category_id, position);
CREATE INDEX IF NOT EXISTS questions_question_media_id_idx ON questions (question_media_id);
CREATE INDEX IF NOT EXISTS questions_answer_media_id_idx ON questions (answer_media_id);

CREATE TABLE IF NOT EXISTS rooms (
    id                     TEXT PRIMARY KEY,
    code                   TEXT NOT NULL,
    quiz_id                TEXT NOT NULL REFERENCES quizzes(id) ON DELETE CASCADE,
    host_id                TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status                 TEXT NOT NULL DEFAULT 'lobby' CHECK (status IN ('lobby', 'playing', 'finished')),
    round_index            INTEGER NOT NULL DEFAULT 0,
    current_question_index INTEGER NOT NULL DEFAULT -1,
    created_at             TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    started_at             TIMESTAMP,
    ended_at               TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS rooms_code_uniq ON rooms (code);
CREATE INDEX IF NOT EXISTS rooms_host_id_idx ON rooms (host_id);

CREATE TABLE IF NOT EXISTS participants (
    id              TEXT PRIMARY KEY,
    room_id         TEXT NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
    nickname        TEXT NOT NULL,
    score           INTEGER NOT NULL DEFAULT 0,
    avatar_media_id TEXT REFERENCES media_objects(id) ON DELETE SET NULL,
    -- emoji_bg is a JSON array (max 3) of the player's Unicode emojis used to
    -- pattern the answer result card. Empty array means the default card.
    emoji_bg        TEXT NOT NULL DEFAULT '[]',
    joined_at       TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS participants_room_id_idx ON participants (room_id);
CREATE INDEX IF NOT EXISTS participants_avatar_media_id_idx ON participants (avatar_media_id);

CREATE TABLE IF NOT EXISTS media_objects (
    id           TEXT PRIMARY KEY,
    owner_id     TEXT REFERENCES users(id) ON DELETE CASCADE,
    room_id      TEXT REFERENCES rooms(id) ON DELETE SET NULL,
    purpose      TEXT NOT NULL DEFAULT 'quiz' CHECK (purpose IN ('quiz', 'avatar')),
    key          TEXT NOT NULL UNIQUE,
    kind         TEXT NOT NULL CHECK (kind IN ('image', 'video', 'audio')),
    content_type TEXT NOT NULL,
    size_bytes   INTEGER NOT NULL CHECK (size_bytes >= 0),
    created_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS media_objects_owner_id_idx ON media_objects (owner_id);
CREATE INDEX IF NOT EXISTS media_objects_room_id_idx ON media_objects (room_id);
