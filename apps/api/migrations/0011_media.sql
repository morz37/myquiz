-- +goose Up
CREATE TABLE media_objects (
    id           TEXT PRIMARY KEY,
    owner_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    key          TEXT NOT NULL UNIQUE,
    url          TEXT NOT NULL,
    kind         TEXT NOT NULL CHECK (kind IN ('image', 'video', 'audio')),
    content_type TEXT NOT NULL,
    size_bytes   BIGINT NOT NULL CHECK (size_bytes >= 0),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX media_objects_owner_id_idx ON media_objects (owner_id);
CREATE INDEX media_objects_owner_url_idx ON media_objects (owner_id, url);

-- +goose Down
DROP TABLE media_objects;
