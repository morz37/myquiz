-- +goose Up
ALTER TABLE rounds ADD COLUMN type TEXT NOT NULL DEFAULT 'svoya' CHECK (type IN ('svoya', 'choice', 'text'));
ALTER TABLE questions ADD COLUMN options JSONB NOT NULL DEFAULT '[]'::jsonb;

-- +goose Down
ALTER TABLE questions DROP COLUMN options;
ALTER TABLE rounds DROP COLUMN type;
