-- +goose Up
ALTER TABLE quizzes ADD COLUMN answer_time_limit_s INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE quizzes DROP COLUMN answer_time_limit_s;
