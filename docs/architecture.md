# Архитектура

## 1. Технологический стек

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
| Искажения селфи | WebGL-шейдер (свой модуль, без зависимостей) |

В дев-режиме: web `3000`, api `8080`. В собранном приложении фронтенд и API живут на одном порту (выбирается на лету), плюс HTTP-хелпер для установки сертификата на порту `+1`.

## 2. Обзор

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
- **web** — раздача встроенного статического экспорта фронтенда (`go:embed`) + SPA-роутинг.

## 3. Realtime-хаб и синхронизация

`internal/game` — сердце realtime. Модель:

- `Hub` держит `map[roomID]*Room` (в памяти).
- Каждая `Room` знает доску/вопросы, фазу игры, подключённых клиентов и таймер.
- Каждому клиенту (host или participant) соответствует `Client` с каналом `send`; отдельная горутина пишет в сокет, плюс ping keep-alive.
- Вместо множества точечных событий сервер рассылает **единое событие `state`** — полный снимок состояния комнаты. Так любой клиент (и после реконнекта) всегда имеет актуальную картину.
- Состояние формируется **отдельно для хоста и для игроков** (хост получает дополнительные поля, например правильные варианты ответа), и рассылается адресно.

## 4. Конечный автомат вопроса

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

## 5. Аутентификация и cookie

- **Пароли**: argon2id (`golang.org/x/crypto/argon2`), encoded-формат `$argon2id$v=19$m=...,t=...,p=...$salt$hash`.
- **Хост**: JWT HS256 (`HOST_JWT_SECRET`) в cookie `host_session` (`Path=/`, HttpOnly, SameSite=Lax, TTL 7 дней). Middleware `RequireHost` парсит токен и кладёт хоста в контекст.
- **Участник**: JWT HS256 (`PARTICIPANT_JWT_SECRET`) в cookie `p_session_{roomId}` с `Path=/api/v1/r/{code}` (совпадает с префиксом participant-API), HttpOnly, SameSite=Lax, TTL 2 часа; claims `sub` (participant_id), `room` (room_id), `nick`. Middleware `RequireParticipant` проверяет подпись, соответствие комнаты, статус и наличие участника.
- **CORS**: настроено `AllowCredentials: true` для `CORS_ORIGIN` (dev).

### Изоляция cookie участника

Ключевое требование — данные игрока живут только в рамках конкретной игры:

- cookie `p_session_{roomId}` c **`Path=/r/{code}`** — браузер физически не отправит её никуда, кроме URL этой игры;
- на каждом запросе/WS-хендшейке участника проверяются подпись, `room` из токена == комната из URL, статус комнаты (`lobby`/`playing`), существование участника в этой комнате.

## 6. Структура репозитория

```
myquiz/
├─ .github/workflows/         # CI: сборка релизов
├─ .env.example               # шаблон переменных окружения (всё опционально)
├─ Makefile                   # команды разработки и сборки
├─ Makefile.desktop           # сборка .app / .dmg
├─ docs/                      # документация
├─ README.md
└─ apps/
   ├─ api/                    # Go backend (встроен в приложение)
   │  ├─ go.mod
   │  ├─ .air.toml            # live-reload
   │  ├─ cmd/
   │  │  ├─ api/main.go       # точка входа API (+ HTTPS/CA)
   │  │  └─ seed/main.go      # создание тестового хоста
   │  └─ internal/
   │     ├─ config/           # конфиг, локальные пути, секреты
   │     ├─ logger/           # slog (text/json)
   │     ├─ db/               # SQLite (schema.sql, миграции, helpers)
   │     ├─ netsvc/           # LAN IP / .local / детект Internet Sharing
   │     ├─ tlsauth/          # локальный CA и сертификат сервера
   │     ├─ auth/             # argon2id, JWT хоста и участника, cookie
   │     ├─ users/            # хосты: сервис + стор
   │     ├─ quizzes/          # квизы/раунды/категории/вопросы
   │     ├─ rooms/            # комнаты/участники (+ emoji_bg): сервис + стор
   │     ├─ game/             # realtime-хаб, конечный автомат, события
   │     ├─ storage/          # локальный диск
   │     ├─ web/              # раздача статического export (embed) + SPA-роутинг
   │     └─ httpx/            # роутер, middleware, хендлеры REST/WS, uploads
   ├─ web/                    # Next.js frontend (static export)
   │  ├─ next.config.ts       # output: "export"
   │  ├─ app/
   │  │  ├─ layout.tsx        # корневой layout + фон + провайдеры
   │  │  ├─ providers.tsx     # TanStack Query
   │  │  ├─ page.tsx          # главная
   │  │  ├─ login/ register/ dashboard/
   │  │  ├─ quizzes/[id]/     # редактор квиза (+ image-crop.tsx)
   │  │  ├─ rooms/[code]/     # пульт ведущего + screen/ — общий экран
   │  │  └─ r/[code]/         # экран игрока (+ camera.tsx — селфи-маски)
   │  ├─ components/          # backdrop, countdown, motion, emoji-background, emoji-picker…
   │  └─ lib/                 # api-клиент, хуки, warp.ts (WebGL-искажения)
   └─ desktop/                # Electron-обёртка (main.js, preload.js, .dmg)
```
