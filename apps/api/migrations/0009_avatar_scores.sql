-- +goose Up
ALTER TABLE participants ADD COLUMN avatar_url TEXT;
ALTER TABLE quizzes ADD COLUMN show_scores BOOLEAN NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE quizzes DROP COLUMN show_scores;
ALTER TABLE participants DROP COLUMN avatar_url;
