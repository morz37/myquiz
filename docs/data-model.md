# Модель данных (SQLite)

Схема описана в `apps/api/internal/db/schema.sql` и применяется идемпотентно при старте (недостающие колонки добавляются миграциями). Таблицы:

- **users** — хосты: `id`, `username` (ник, вход по нему), `password_hash`, `display_name`, `created_at`, `updated_at`, а также легаси-колонка `email` (не используется). Уникальный индекс на `lower(username)`.
- **quizzes** — квизы хоста: `owner_id`, `title`, `description`, `default_time_limit_s`, `default_points`, `show_scores` (показывать ли рейтинг игрокам), `correct_sound_media_id`/`wrong_sound_media_id` (короткие звуки для кнопок «Правильно»/«Неправильно», играют на общем экране).
- **rounds** — раунды: `type` (`svoya`/`choice`/`text`), `title`, `host_comment`, `negative_on_wrong`, `answer_mode` (`voice`/`text`), `first_value`, `value_step`, `column_count`, `timer_enabled`, `question_display` (`text`/`category_value`), `host_picks_responder`, `position`.
- **categories** — категории (строки доски) внутри раунда: `round_id`, `title`, `host_comment`, `position`.
- **questions** — вопросы: `category_id`, `column_index` (колонка=балл для svoya), `question_text`, `answer_text`, `question_media_id`/`answer_media_id` (ссылки на `media_objects`), `options` (TEXT с JSON — варианты для choice), `position`.
- **rooms** — комнаты: `code` (6 симв.), `quiz_id`, `host_id`, `status` (`lobby`/`playing`/`finished`), `round_index`, `created_at`, `started_at`, `ended_at`.
- **participants** — игроки: `room_id`, `nickname`, `score`, `avatar_media_id` (ссылка на `media_objects`), `emoji_bg` (TEXT, JSON-массив из 0–3 эмодзи — фон карточки результата), `joined_at`, `last_seen_at`. Без ссылки на `users` — никакой связи между комнатами.
- **media_objects** — медиафайлы: `owner_id` (хост для медиа вопросов), `room_id` (для аватаров), `purpose` (`quiz`/`avatar`), `key`, `kind`, `content_type`, `size_bytes`. Ссылки на файлы хранятся по `id`, а URL строится на чтении.

> `answers` из ранней модели удалена (0006). Очки начисляются в `participants.score`; реакция/попытки живут в realtime-состоянии комнаты.

## emoji_bg

- Хранится как JSON-строка (`'[]'` по умолчанию) с массивом Unicode-эмодзи (не более 3).
- Читается/пишется в `rooms/store.go` (`parseEmojis`, `SetParticipantEmojis`), валидируется в `rooms/service.go` (`normalizeEmojis`, `validEmoji`).
- Попадает в realtime-состояние как `scores[].emoji_bg` (см. [api.md](api.md)).
- Миграция колонки — идемпотентная, в `internal/db/pool.go`.
