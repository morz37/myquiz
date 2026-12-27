-- +goose Up
-- Column values are configured once per round; categories become rows.
ALTER TABLE rounds ADD COLUMN value_step INTEGER NOT NULL DEFAULT 100;
ALTER TABLE rounds ADD COLUMN column_count INTEGER NOT NULL DEFAULT 5;

ALTER TABLE questions ADD COLUMN column_index INTEGER NOT NULL DEFAULT 0;

UPDATE questions q
SET column_index = GREATEST(0, (q.value - r.first_value) / NULLIF(r.value_step, 0))
FROM categories c
JOIN rounds r ON r.id = c.round_id
WHERE c.id = q.category_id AND r.value_step > 0;

ALTER TABLE questions DROP COLUMN value;

-- +goose Down
ALTER TABLE questions ADD COLUMN value INTEGER NOT NULL DEFAULT 100;
UPDATE questions q
SET value = r.first_value + q.column_index * r.value_step
FROM categories c
JOIN rounds r ON r.id = c.round_id
WHERE c.id = q.category_id;
ALTER TABLE questions DROP COLUMN column_index;
ALTER TABLE rounds DROP COLUMN column_count;
ALTER TABLE rounds DROP COLUMN value_step;
