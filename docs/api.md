# HTTP API и WebSocket

## HTTP API

Базовый префикс: `/api/v1` (кроме участника и служебных).

**Служебное**
- `GET /healthz` — проверка живости.
- `GET /api/v1/media/*` — раздача медиафайлов по ключу (бэкенд приватный).

**Auth (хост)**
- `POST /api/v1/auth/register`, `POST /api/v1/auth/login`, `POST /api/v1/auth/logout`
- `POST /api/v1/auth/reset-password` — сброс пароля по нику (без почты)
- `GET /api/v1/me` — текущий хост

**Квизы (хост, защищено `RequireHost`)**
- `GET/POST /api/v1/quizzes`
- `GET/PUT/DELETE /api/v1/quizzes/{quizID}`
- `POST /api/v1/quizzes/{quizID}/rounds`, `PUT /api/v1/quizzes/{quizID}/rounds/reorder`
- `PUT/DELETE /api/v1/quizzes/{quizID}/rounds/{roundID}`
- `POST /api/v1/quizzes/{quizID}/rounds/{roundID}/categories`, `PUT .../categories/reorder`
- `PUT/DELETE /api/v1/quizzes/{quizID}/categories/{categoryID}`
- `POST /api/v1/quizzes/{quizID}/categories/{categoryID}/questions`
- `PUT/DELETE /api/v1/quizzes/{quizID}/questions/{questionID}`

**Комнаты (хост, `RequireHost`)**
- `POST /api/v1/rooms` — создать комнату по `quiz_id`
- `GET /api/v1/rooms/{code}` — комната + участники
- `GET /api/v1/rooms/{code}/ws` — WebSocket ведущего
- Управление: `POST /api/v1/rooms/{code}/{start|select|show|skip|reveal|correct|wrong|complete|stop|resume|round|end}`
- `POST /api/v1/uploads` — загрузка медиа (multipart, возвращает `id`/`url`)
- `GET /api/v1/storage` — занято/лимит квоты хоста

**Участник**
- `GET /r/{code}/info` — публичная сводка комнаты (для страницы входа)
- `POST /r/{code}/join` — ник → выдаётся cookie `p_session_{roomId}` (`Path=/r/{code}`); принимает необязательный `emoji_bg` (0–3 эмодзи)
- `GET /r/{code}/me` — состояние участника (cookie), включает `participant.emoji_bg`
- `POST /r/{code}/avatar` — загрузка селфи-аватара (cookie)
- `PUT /r/{code}/emoji` — сохранение emoji-фона карточки результата: тело `{ "emoji_bg": ["🐷","🐮","🐔"] }`, ответ `{ "participant": {..., "emoji_bg": [...] } }`
- `GET /r/{code}/ws` — WebSocket участника

### Ограничения и валидация emoji-фона

- Максимум **3** эмодзи; пустой массив разрешён.
- Каждый элемент — ровно один Unicode-эмодзи (проверка на сервере: пиктограмма, флаг, ZWJ-последовательность; скин-тоны и variation selectors допускаются). Текст, разметка и склейка нескольких эмодзи в одну строку отклоняются (`422 validation_error`).
- После сохранения изменения сразу рассылаются всем клиентам комнаты (через событие `state`).

## WebSocket-протокол

Один путь на участника (`/r/{code}/ws`) и один на хоста (`/api/v1/rooms/{code}/ws`). Cookie подставляется браузером автоматически (по домену/пути), поэтому токен не нужен в query string.

**Сервер → клиенты: событие `state`** (один снимок состояния):
```jsonc
{
  "type": "state",
  "status": "lobby|playing|finished",
  "quiz_title": "...",
  "show_scores": true,
  "correct_sound_url": null, "wrong_sound_url": null,
  "round_type": "svoya|choice|text",
  "round_index": 0, "round_count": 2,
  "question_index": 0, "question_total": 5,
  "board": [ { "id": "...", "title": "Раунд 1", "values": [100,200],
              "rows": [ { "category_id": "...", "title": "История",
                          "cells": [ { "question_id": "...", "value": 100,
                                       "answered": false, "has_question": true } ] } ] } ],
  "current": { "question_id": "...", "type": "choice", "category_title": "...",
               "value": 100, "question_text": "...", "question_media_url": null,
               "answer_text": "...", "options": [ {"index":0,"text":"..."} ],
               "time_limit_s": 30, "deadline": 1735000000000,
               "question_hidden": false, "revealed": false },
  "scores": [ { "participant_id": "...", "nickname": "Жупел", "score": 100,
                "avatar_url": "...", "emoji_bg": ["🐷","🐮","🐔"] } ],
  "phase": "playing", "paused": false, "buzz_open": true,
  "buzzed": [ { "participant_id": "...", "nickname": "...", "reaction_ms": 609 } ],
  "wrong_players": [], "attempt_log": [],
  "correct_options": [1], "last_result": "correct",
  "answers": { "<participantId>": "1" },
  "admin_correct_options": [1]        // только для host-клиента
}
```

`scores[].emoji_bg` — индивидуальный emoji-фон карточки результата каждого игрока: общий экран берёт набор отвечающего игрока и рисует его паттерн в карточке.

**Клиент (участник) → сервер:**
- `{ "type": "buzz" }` — нажать «Ответить» (режим «Своя игра»), с фиксацией первого.
- `{ "type": "answer", "option": "2" }` — ответ вариантом (режим «Варианты»).
- `{ "type": "answer", "text": "Париж" }` — текстовый ответ (режим «Напиши ответ»).

Ответ можно менять и переотправлять, пока вопрос идёт.
