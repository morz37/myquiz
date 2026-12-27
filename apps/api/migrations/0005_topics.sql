-- +goose Up
CREATE TABLE topics (
    id         TEXT PRIMARY KEY,
    quiz_id    TEXT NOT NULL REFERENCES quizzes(id) ON DELETE CASCADE,
    title      TEXT NOT NULL,
    points     INTEGER NOT NULL DEFAULT 1000,
    position   INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX topics_quiz_id_position_idx ON topics (quiz_id, position);

ALTER TABLE questions ADD COLUMN topic_id TEXT REFERENCES topics(id) ON DELETE CASCADE;

-- One default topic per quiz that already has questions.
INSERT INTO topics (id, quiz_id, title, points, position)
SELECT gen_random_uuid()::text, q.quiz_id, 'Основное', COALESCE(MAX(q.points), 1000), 0
FROM questions q
GROUP BY q.quiz_id;

UPDATE questions q
SET topic_id = t.id
FROM topics t
WHERE t.quiz_id = q.quiz_id;

ALTER TABLE questions ALTER COLUMN topic_id SET NOT NULL;

CREATE INDEX questions_topic_id_position_idx ON questions (topic_id, position);

-- +goose Down
DROP INDEX questions_topic_id_position_idx;
ALTER TABLE questions DROP COLUMN topic_id;
DROP TABLE topics;
