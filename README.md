# myquiz

Self-hosted онлайн-квиз в реальном времени для игры с друзьями, в стиле Kahoot/Quizizz и «Своей игры», с дизайном, вдохновлённым PS5 (тёмная тема, стекло/blur, свечение, градиенты, анимации, анимированный фон из частиц и лучей света).

Ведущий (хост) создаёт квиз, запускает комнату и получает ссылку + QR-код. Игроки подключаются со своих телефонов/ПК: вводят ник, делают селфи-аватар и играют в реальном времени. Ведущий управляет игрой со своего «пульта», а на большом экране показывается общая игровая доска/вопрос, которые видят все участники.

Проект полностью локальный: одно macOS-приложение (Electron) со встроенным Go API, SQLite-базой и медиа на диске. Никаких внешних сервисов, БД и Docker — фронтенд собирается в статический экспорт и отдаётся тем же Go-сервером с одного origin.

---

## 1. Возможности

**Хост (ведущий)**
- Регистрация / логин / логаут (обязательный аккаунт, анонимных хостов нет).
- Личный кабинет и CRUD квизов.
- Редактор квиза: раунды → категории → вопросы, с загрузкой изображений и кропом.
- Типы раундов: «Своя игра» (доска категории × баллы), «Вопросы с вариантами ответов», «Напиши правильный ответ».
- Управление игрой: выбор вопроса, показ вопроса/ответа, определение отвечающего (звонок), «Правильно/Неправильно», «Стоп/Продолжить», «Завершить», переключение раундов.
- Пульт управления + отдельный «общий экран» для показа на проекторе.
- Таблица ответов игроков по ходу вопроса.

**Игрок (участник)**
- Вход по ссылке/QR: ник + селфи через камеру устройства (аватар в кружке).
- Лобби с ожиданием и списком игроков.
- Realtime-игра: большая кнопка «Ответить» (звонок, кто первый), варианты ответа или текстовый ввод.
- Общий рейтинг (показ можно отключить в настройках квиза).
- Reconnect: перезагрузка страницы возвращает в ту же игру под тем же ником и счётом.

**Дизайн**
- Анимированный фон (canvas-частицы + лучи света), эффекты по результатам ответа (салют/падение светлячков).
- Адаптив: mobile-first для игрока, desktop-«пульт» для ведущего.

---

## 2. Технологический стек

| Слой | Технология |
|---|---|
| Backend | Go 1.27 |
| HTTP-роутер | `github.com/go-chi/chi/v5` + `go-chi/cors` |
| WebSocket | `github.com/coder/websocket` (+ `wsjson`) |
| БД | SQLite (`modernc.org/sqlite`, чистый Go, без cgo) |
| Схема | `apps/api/internal/db/schema.sql` (применяется при старте) |
| Построение SQL | `github.com/Masterminds/squirrel` |
| Auth | JWT (`golang-jwt/jwt/v5`) в httpOnly cookie, пароли argon2id |
| ID | `google/uuid`; короткие коды комнат — свой генератор 6 символов |
| Конфиг | `os.Getenv` + `joho/godotenv`, struct в `internal/config` |
| Логи | стандартный `log/slog` |
| Хранение файлов | локальный диск (`~/Library/Application Support/myquiz/media`) |
| Упаковка | Electron (`apps/desktop`) + Go-sidecar, `.dmg` через `electron-builder` |
| Live-reload Go | `air` |
| Frontend | Next.js 16 (App Router, Turbopack) + React 19 + TypeScript |
| Стили | Tailwind CSS v4 |
| Анимации | `framer-motion` |
| Серверное состояние | TanStack Query |
| Кроп изображений | `react-easy-crop` |
| QR-код | `react-qr-code` |

В дев-режиме: web `3000`, api `8080`. В собранном приложении фронтенд и API живут на одном порту (выбирается на лету), плюс HTTP-хелпер для установки сертификата на порту `+1`.

---

## 3. Архитектура

### 3.1 Обзор

```
Приложение macOS (Electron)
  ├── main — окна UI и «доски», трей, запуск sidecar, сеть
  └── Go sidecar (один origin: статический фронт + API + WS)
        ├── httpx (REST + WS handlers) + web (раздача export)
        ├── services (auth/users, quizzes, rooms)
        ├── game (realtime-хаб, конечный автомат)
        ├── stores (squirrel → database/sql) ──▶ SQLite (файл myquiz.db)
        └── storage (FS) ──▶ локальная папка media/

Браузеры игроков подключаются к тому же Go-серверу по LAN-адресу (http/https).
```

Бэкенд разделён на слои:

- **httpx** — HTTP/REST-хендлеры, middleware, WS-хендлеры, JSON-ответы.
- **Сервисы** (`users`, `quizzes`, `rooms`) — доменная логика и валидация; дергают сторы.
- **Сторы** (`users`, `quizzes`, `rooms`) — доступ к БД через squirrel + `database/sql` (SQLite).
- **game** — realtime-ядро: `Hub` управляет живыми комнатами в памяти и рассылает состояние по WebSocket.
- **storage** — хранилище медиа на локальном диске.

### 3.2 Realtime-хаб и синхронизация

`internal/game` — сердце realtime. Модель:

- `Hub` держит `map[roomID]*Room` (в памяти).
- Каждая `Room` знает доску/вопросы, фазу игры, подключённых клиентов и таймер.
- Каждому клиенту (host или participant) соответствует `Client` с каналом `send`; отдельная горутина пишет в сокет, плюс ping keep-alive.
- Вместо множества точечных событий сервер рассылает **единое событие `state`** — полный снимок состояния комнаты. Так любой клиент (и после реконнекта) всегда имеет актуальную картину.
- Состояние формируется **отдельно для хоста и для игроков** (хост получает дополнительные поля, например правильные варианты ответа), и рассылается адресно.

### 3.3 Конечный автомат вопроса

Ход вопроса управляется сервером как state machine (а не набором независимых условий):

| Состояние | Что происходит |
|---|---|
| `waiting` | вопрос не выбран |
| `question_selected` | вопрос выбран, кнопки ответа заблокированы, текст скрыт |
| `playing` | ведущий «Показал вопрос»: кнопки активны, идёт отсчёт времени |
| `answer_locked` | зафиксирован первый нажавший (звонок), остальные заблокированы |
| `answer_revealed` | правильный ответ показан |
| `retry` | предыдущий ответил неверно, доступна новая попытка |
| `completed` | вопрос завершён |

Переходы инициируются действиями ведущего (REST) и нажатиями игроков (WS), контролируются сервером и мгновенно транслируются всем клиентам. Определение первого нажавшего — **на сервере** (защита от двойного нажатия и гонок), время реакции считается от старта попытки в миллисекундах.

### 3.4 Изоляция cookie участника

Ключевое требование — данные игрока живут только в рамках конкретной игры:

- **Хост**: `host_session`, JWT в httpOnly cookie, `Path=/`, `SameSite=Lax`.
- **Участник**: cookie `p_session_{roomId}` с **`Path=/r/{code}`** — браузер физически не отправит её никуда, кроме URL этой игры. Отдельный секрет `PARTICIPANT_JWT_SECRET`, claims `sub/room/nick/iat/exp`.
- На каждом запросе/WS-хендшейке участника проверяется: подпись, `room` из токена == комната из URL, статус комнаты (`lobby`/`playing`), существование участника в этой комнате.

---

## 4. Структура репозитория

```
myquiz/
├─ .env.example              # шаблон переменных окружения (всё опционально)
├─ Makefile                  # команды разработки и сборки
├─ README.md
└─ apps/
   ├─ api/                   # Go backend (встроен в приложение)
   │  ├─ go.mod
   │  ├─ .air.toml           # live-reload
   │  ├─ cmd/
   │  │  ├─ api/main.go      # точка входа API (+ HTTPS/CA)
   │  │  └─ seed/main.go     # создание тестового хоста
   │  └─ internal/
   │     ├─ config/          # конфиг, локальные пути, секреты
   │     ├─ logger/          # slog (text/json)
   │     ├─ db/              # SQLite (schema.sql, DBTX, helpers)
   │     ├─ netsvc/          # LAN IP / .local / детект Internet Sharing
   │     ├─ tlsauth/         # локальный CA и сертификат сервера
   │     ├─ auth/            # argon2id, JWT хоста и участника, cookie
   │     ├─ users/           # хосты: сервис + стор
   │     ├─ quizzes/         # квизы/раунды/категории/вопросы: сервис + стор + модель
   │     ├─ rooms/           # комнаты/участники: сервис + стор + код комнаты
   │     ├─ game/            # realtime-хаб, конечный автомат, события
   │     ├─ storage/         # локальный диск
   │     ├─ web/             # раздача статического export (embed) + SPA-роутинг
   │     └─ httpx/           # роутер, middleware, хендлеры REST/WS, uploads
   ├─ web/                   # Next.js frontend (static export)
   │  ├─ next.config.ts      # output: "export"
   │  ├─ app/
   │  │  ├─ layout.tsx       # корневой layout + фон + провайдеры
   │  │  ├─ providers.tsx    # TanStack Query
   │  │  ├─ page.tsx         # главная
   │  │  ├─ login/ register/ dashboard/
   │  │  ├─ quizzes/[id]/    # редактор квиза (+ image-crop.tsx)
   │  │  ├─ rooms/[code]/    # пульт ведущего + screen/ — общий экран
   │  │  └─ r/[code]/        # экран игрока (+ camera.tsx)
   │  ├─ components/         # backdrop, connection-card, countdown, motion, timer-bar
   │  └─ lib/                # api-клиент, хуки auth/quizzes/rooms/game/uploads/server/desktop
   └─ desktop/               # Electron-обёртка (main.js, preload.js, .dmg)
```

---

## 5. Модель данных (SQLite)

Схема описанa в `apps/api/internal/db/schema.sql` и применяется идемпотентно при старте. Таблицы:

- **users** — хосты: `id`, `username` (ник, вход по нему), `password_hash`, `display_name`, `created_at`, `updated_at`, а также легаси-колонка `email` (не используется). Уникальный индекс на `lower(username)`.
- **quizzes** — квизы хоста: `owner_id`, `title`, `description`, `default_time_limit_s`, `default_points`, `show_scores` (показывать ли рейтинг игрокам), `correct_sound_media_id`/`wrong_sound_media_id` (короткие звуки для кнопок «Правильно»/«Неправильно», играют на общем экране).
- **rounds** — раунды: `type` (`svoya`/`choice`/`text`), `title`, `host_comment`, `negative_on_wrong`, `answer_mode` (`voice`/`text`), `first_value`, `value_step`, `column_count`, `timer_enabled`, `question_display` (`text`/`category_value`), `host_picks_responder`, `position`.
- **categories** — категории (строки доски) внутри раунда: `round_id`, `title`, `host_comment`, `position`.
- **questions** — вопросы: `category_id`, `column_index` (колонка=балл для svoya), `question_text`, `answer_text`, `question_media_id`/`answer_media_id` (ссылки на `media_objects`), `options` (TEXT с JSON — варианты для choice), `position`.
- **rooms** — комнаты: `code` (6 симв.), `quiz_id`, `host_id`, `status` (`lobby`/`playing`/`finished`), `round_index`, `created_at`, `started_at`, `ended_at`.
- **participants** — игроки: `room_id`, `nickname`, `score`, `avatar_media_id` (ссылка на `media_objects`), `joined_at`, `last_seen_at`. Без ссылки на `users` — никакой связи между комнатами.
- **media_objects** — медиафайлы: `owner_id` (хост для медиа вопросов), `room_id` (для аватаров), `purpose` (`quiz`/`avatar`), `key`, `kind`, `content_type`, `size_bytes`. Ссылки на файлы хранятся по `id`, а URL строится на чтении.

> `answers` из ранней модели удалена (0006). Очки начисляются в `participants.score`; реакция/попытки живут в realtime-состоянии комнаты.

---

## 6. HTTP API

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
- `POST /r/{code}/join` — ник → выдаётся cookie `p_session_{roomId}` (`Path=/r/{code}`)
- `GET /r/{code}/me` — состояние участника (cookie)
- `POST /r/{code}/avatar` — загрузка селфи-аватара (cookie)
- `GET /r/{code}/ws` — WebSocket участника

---

## 7. WebSocket-протокол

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
  "scores": [ { "participant_id": "...", "nickname": "Жупел", "score": 100, "avatar_url": "..." } ],
  "phase": "playing", "paused": false, "buzz_open": true,
  "buzzed": [ { "participant_id": "...", "nickname": "...", "reaction_ms": 609 } ],
  "wrong_players": [], "attempt_log": [],
  "correct_options": [1], "last_result": "correct",
  "answers": { "<participantId>": "1" },
  "admin_correct_options": [1]        // только для host-клиента
}
```

**Клиент (участник) → сервер:**
- `{ "type": "buzz" }` — нажать «Ответить» (режим «Своя игра»), с фиксацией первого.
- `{ "type": "answer", "option": "2" }` — ответ вариантом (режим «Варианты»).
- `{ "type": "answer", "text": "Париж" }` — текстовый ответ (режим «Напиши ответ»).

Ответ можно менять и переотправлять, пока вопрос идёт.

---

## 8. Аутентификация и cookie

- **Пароли**: argon2id (`golang.org/x/crypto/argon2`), encoded-формат `$argon2id$v=19$m=...,t=...,p=...$salt$hash`.
- **Хост**: JWT HS256 (`HOST_JWT_SECRET`) в cookie `host_session` (`Path=/`, HttpOnly, SameSite=Lax, TTL 7 дней). Middleware `RequireHost` парсит токен и кладёт хоста в контекст.
- **Участник**: JWT HS256 (`PARTICIPANT_JWT_SECRET`) в cookie `p_session_{roomId}` с `Path=/api/v1/r/{code}` (совпадает с префиксом participant-API), HttpOnly, SameSite=Lax, TTL 2 часа; claims `sub` (participant_id), `room` (room_id), `nick`. Middleware `RequireParticipant` проверяет подпись, соответствие комнаты, статус и наличие участника.
- **CORS**: настроено `AllowCredentials: true` для `CORS_ORIGIN` (dev).

---

## 9. Хранение медиа

Медиа хранится на локальном диске в `MEDIA_DIR` (по умолчанию `<data dir>/media`). Внешнего объектного хранилища нет.

Файлы раздаются через `GET /api/v1/media/{key}`: API находит объект в `media_objects`, стримит его с диска и отдаёт с `Content-Type`, `Content-Length`, `X-Content-Type-Options: nosniff` и immutable-кэшем. Ключи непредсказуемы (128 бит), поэтому доступ работает для ведущего, игроков и общего экрана без отдельной авторизации. URL строится из `MEDIA_PUBLIC_URL` (по умолчанию относительный `/api/v1/media`, чтобы клиент использовал свой origin).

Загрузки: `POST /api/v1/uploads` (хост, медиа к вопросу) и `POST /api/v1/r/{code}/avatar` (участник, селфи). Проверяются тип (изображения PNG/JPEG/WebP/GIF/AVIF, видео MP4/WebM/MOV, аудио MP3/M4A/AAC/OGG/WAV/FLAC), размер (фото ≤2 МБ, аудио ≤10 МБ, видео ≤20 МБ) и реальное содержимое (сниффинг байтов должен совпадать с заявленным типом; активный контент — HTML/SVG/XML — отклоняется). Медиа вопросов учитывается в квоте хоста (300 МБ). Непривязанные объекты старше `MEDIA_GC_GRACE` удаляются фоновой задачей (`MEDIA_GC_INTERVAL`). На клиенте изображения кропаются (`react-easy-crop`), аудио обрезается, видео перекодируется в WebM, селфи делается через `getUserMedia`.

---

## 10. Фронтенд (Next.js)

**Маршруты (App Router)**
- `/` — главная
- `/login`, `/register` — вход/регистрация хоста
- `/dashboard` — список квизов, создание, запуск комнаты
- `/quizzes/[id]` — редактор (раунды/категории/вопросы, медиа, кроп)
- `/rooms/[code]` — пульт ведущего
- `/rooms/[code]/screen` — общий экран для показа
- `/r/[code]` — экран игрока (join, лобби, вопрос/ответ)

**Ключевые модули**
- `lib/api.ts` — fetch-обёртка с `credentials: "include"`.
- `lib/auth.ts`, `lib/quizzes.ts`, `lib/rooms.ts`, `lib/game.ts`, `lib/uploads.ts` — типы и хуки TanStack Query, WS-хук `useGameSocket`, элементы управления `useRoomControls`.
- `components/backdrop.tsx` (canvas-фон: частицы + лучи + эффекты), `countdown.tsx` (таймер вопроса), `motion.tsx` (анимации), `timer-bar.tsx`.
- `next.config.ts` — dev-rewrites: `/api/:path*` и подпути `/r/:code/*` проксируются на Go API; WS подключается напрямую к `:8080`.

---

## 11. Игровые режимы и флоу

**Своя игра** (`svoya`): доска «категории-строки × баллы-колонки». Ведущий выбирает ячейку → «Показать вопрос» → игроки жмут «Ответить» (кто первый — фиксируется на сервере с временем реакции) → ведущий «Правильно/Неправильно». При неверном ответе игрок исключается, остальные могут нажать снова (retry). Все баллы ячейки — колонки, настраиваются один раз на раунд.

**Вопросы с вариантами** (`choice`): вопросы идут по порядку. Ведущий «Показать вопрос» → игроки выбирают вариант и «Отправить ответ» (можно менять до раскрытия) → ведущий «Завершить» (или таймер) → правильный вариант подсвечивается зелёным, сервер начисляет очки верным. Варианты показываются только на устройствах игроков; на общем экране только вопрос и таймер.

**Напиши правильный ответ** (`text`): аналогично, но игрок вводит ответ текстом; сравнение — серверное (без учёта регистра и лишних пробелов).

**Таймер** (если включён в раунде): отсчёт останавливается, когда игрок нажал «Ответить» (режим «Своя игра»), и возобновляется при новой попытке. По истечении времени ответ автоматически не раскрывается — вопрос ставится на паузу, и ведущий сам решает, что делать («Продолжить»/«Показать ответ»/«Пропустить»). Кнопка «Стоп» также останавливает таймер; «Продолжить» — возобновляет с остатка.

**Переходы/завершение**: когда вопросы раунда заканчиваются, «Следующий вопрос» переходит к следующему раунду. «Завершить» закрывает комнату.

---

## 12. Запуск и сборка

**Требования**: Go 1.27+, Node 20+. Docker/Postgres/MinIO/`goose` больше не нужны.

```bash
# разработка: API :8080 + web :3000 (или make api / make web по отдельности)
make dev

# приложение macOS: полная сборка .dmg
make desktop      # → apps/desktop/dist/myquiz-<version>-arm64.dmg
```

Полный список команд — в разделе «Команды» ниже.

Приложение для macOS — это один универсальный Go-бинарник (arm64+x86_64), который отдаёт и статический фронт, и API на одном origin. Данные: `~/Library/Application Support/myquiz` (`myquiz.db`, `media/`, `secrets.json`, `tls/` — локальный CA).

**Подключение игроков.** Режим A (общий Wi-Fi): приложение показывает LAN-адрес, QR и `<hostname>.local`. Режим C (Mac как точка доступа): карточка «Подключение игроков» ведёт в macOS «Общий доступ к интернету» (нужны права админа); macOS требует источник раздачи, иначе проще хотспот с телефона (к нему подключаются и Mac, и игроки).

**HTTPS и камера.** Live-селфи требует secure context, поэтому приложение работает по HTTPS с локальным CA. Игроки один раз ставят сертификат: `http://<LAN-IP>:<порт+1>` → `ca.crt`.

### Переменные окружения (`.env`)

Все переменные опциональны; приложение работает без них.

| Переменная | Назначение |
|---|---|
| `APP_ENV` | окружение (`development`/`production`) |
| `PORT` | порт API |
| `BIND_ADDR` | интерфейс прослушивания (`0.0.0.0` — доступно игрокам в сети) |
| `MYQUIZ_DATA_DIR` | корень локального состояния (по умолчанию `~/Library/Application Support/myquiz`) |
| `DB_PATH` / `MEDIA_DIR` | пути к SQLite и медиа (по умолчанию внутри data dir) |
| `MYQUIZ_HTTPS` | `1` — обслуживать по HTTPS с локальным CA |
| `SECURE_COOKIES` | пометить сессионные cookie как Secure (по умолчанию = `MYQUIZ_HTTPS`) |
| `HOST_JWT_SECRET` / `PARTICIPANT_JWT_SECRET` | секреты JWT (иначе генерируются в `secrets.json`) |
| `CORS_ORIGIN` | origin фронтенда для CORS (нужно только для `next dev`) |
| `MEDIA_PUBLIC_URL` | базовый URL раздачи медиа (по умолчанию `/api/v1/media`) |
| `MEDIA_GC_INTERVAL` / `MEDIA_GC_GRACE` | период и «льготный» срок очистки непривязанных медиа |

### Команды

Разработка — основной `Makefile`:

| Команда | Что делает |
|---|---|
| `make dev` | API (`:8080`) + web (`:3000`) |
| `make api` / `make web` | запустить по отдельности |
| `make seed` | тестовый хост `test` / `test1234` |
| `make tidy` | `go mod tidy` |

Сборка macOS — основной `Makefile` и отдельный `Makefile.desktop`:

| Команда | Что делает |
|---|---|
| `make desktop` | полная сборка: web-export → sidecar → `.dmg` |
| `make web-export` | статический фронт → embed в Go |
| `make desktop-bin` | универсальный Go-sidecar (arm64+x86_64) |
| `make -f Makefile.desktop app` | готовый `.app` (быстро, без DMG) |
| `make -f Makefile.desktop dmg` | только `.dmg` |
| `make -f Makefile.desktop all` | и `.app`, и `.dmg` |
| `make -f Makefile.desktop run` | собрать `.app` и открыть |
| `make -f Makefile.desktop clean` | удалить артефакты |

Артефакты: `apps/desktop/dist/myquiz-<version>-arm64.dmg`, `apps/desktop/dist/mac-arm64/myquiz.app`. Подпись/нотаризация выключены (локальная сборка).

---

## 13. Проверка

- Бэкенд: `cd apps/api && go build ./... && go vet ./... && gofmt -l .`
- Фронтенд: `cd apps/web && npx tsc --noEmit && npm run lint && npm run build`
- Сквозные сценарии (через WS/REST): регистрация/логин хоста, CRUD квиза, старт комнаты, join игроков, звонок (порядок нажатий), «Правильно/Неправильно» с ретраем, варианты с автоподсчётом, автопереход между раундами, reconnect.

---

## 14. Ограничения и что вне текущего объёма

- Один инстанс API: состояние комнат — в памяти (не переживает рестарт полностью; комнаты перезагружаются из БД). Redis PubSub/мультиинстанс — вне объёма.
- Аудио/видео сохраняются как есть; серверного транскодинга/ffmpeg-воркера нет (вся обработка — на клиенте).
- Очистка аватаров: файлы регистрируются в `media_objects` и удаляются фоновым GC; при удалении комнаты объекты становятся осиротевшими и вычищаются той же задачей.
- Партии/шаблоны/копирование квизов, OAuth, командная игра, расширенная статистика — вне объёма.
- Фото игрока — только с камеры (загрузка из галереи/файлов намеренно отключена).
