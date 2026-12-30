-- +goose Up
CREATE UNIQUE INDEX answers_participant_question_uniq ON answers (participant_id, question_id);

-- +goose Down
DROP INDEX answers_participant_question_uniq;
