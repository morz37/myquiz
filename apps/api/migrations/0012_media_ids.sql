-- +goose Up
-- Avatars belong to a participant/room, not a host, so owner_id becomes optional
-- and objects are tagged with their purpose and (for avatars) the room.
ALTER TABLE media_objects ALTER COLUMN owner_id DROP NOT NULL;
ALTER TABLE media_objects ADD COLUMN room_id TEXT REFERENCES rooms(id) ON DELETE SET NULL;
ALTER TABLE media_objects ADD COLUMN purpose TEXT NOT NULL DEFAULT 'quiz' CHECK (purpose IN ('quiz', 'avatar'));

-- Questions reference media objects by id instead of storing a raw URL.
ALTER TABLE questions ADD COLUMN question_media_id TEXT REFERENCES media_objects(id) ON DELETE SET NULL;
ALTER TABLE questions ADD COLUMN answer_media_id TEXT REFERENCES media_objects(id) ON DELETE SET NULL;

UPDATE questions q SET question_media_id = m.id FROM media_objects m WHERE q.question_media_url = m.url;
UPDATE questions q SET answer_media_id = m.id FROM media_objects m WHERE q.answer_media_url = m.url;

ALTER TABLE questions DROP COLUMN question_media_url;
ALTER TABLE questions DROP COLUMN answer_media_url;

-- Participants reference their avatar media object by id.
ALTER TABLE participants ADD COLUMN avatar_media_id TEXT REFERENCES media_objects(id) ON DELETE SET NULL;
UPDATE participants p SET avatar_media_id = m.id FROM media_objects m WHERE p.avatar_url = m.url;
ALTER TABLE participants DROP COLUMN avatar_url;

-- URLs are now derived from the key through the API, so the stored url is gone.
DROP INDEX IF EXISTS media_objects_owner_url_idx;
ALTER TABLE media_objects DROP COLUMN url;

CREATE INDEX media_objects_room_id_idx ON media_objects (room_id);
CREATE INDEX questions_question_media_id_idx ON questions (question_media_id);
CREATE INDEX questions_answer_media_id_idx ON questions (answer_media_id);
CREATE INDEX participants_avatar_media_id_idx ON participants (avatar_media_id);

-- +goose Down
DROP INDEX IF EXISTS participants_avatar_media_id_idx;
DROP INDEX IF EXISTS questions_answer_media_id_idx;
DROP INDEX IF EXISTS questions_question_media_id_idx;
DROP INDEX IF EXISTS media_objects_room_id_idx;

ALTER TABLE media_objects ADD COLUMN url TEXT NOT NULL DEFAULT '';
ALTER TABLE media_objects DROP COLUMN purpose;
ALTER TABLE media_objects DROP COLUMN room_id;
ALTER TABLE media_objects ALTER COLUMN owner_id SET NOT NULL;
CREATE INDEX media_objects_owner_url_idx ON media_objects (owner_id, url);

ALTER TABLE participants ADD COLUMN avatar_url TEXT;
ALTER TABLE participants DROP COLUMN avatar_media_id;

ALTER TABLE questions ADD COLUMN question_media_url TEXT;
ALTER TABLE questions ADD COLUMN answer_media_url TEXT;
ALTER TABLE questions DROP COLUMN answer_media_id;
ALTER TABLE questions DROP COLUMN question_media_id;
