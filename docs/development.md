# Разработка и сборка

**Требования**: Go 1.27+, Node 20+. Docker/Postgres/MinIO/`goose` не нужны.

```bash
make dev            # разработка: API :8080 + web :3000
make seed           # тестовый ведущий test / test1234
make desktop        # приложение macOS: полная сборка .dmg
```

Приложение для macOS — это один универсальный Go-бинарник (arm64 + x86_64), который отдаёт и статический фронт, и API на одном origin. Данные: `~/Library/Application Support/myquiz` (`myquiz.db`, `media/`, `secrets.json`, `tls/` — локальный CA).

## Данные и запуск как приложения

- Данные в дев-режиме можно переопределить через `MYQUIZ_DATA_DIR`.

## Подключение игроков

- **Режим A (общий Wi-Fi):** приложение показывает LAN-адрес, QR и `<hostname>.local`.
- **Режим C (Mac как точка доступа):** карточка «Подключение игроков» ведёт в macOS «Общий доступ к интернету» (нужны права админа); macOS требует источник раздачи, иначе проще хотспот с телефона (к нему подключаются и Mac, и игроки).

## HTTPS и камера

Live-селфи требует secure context, поэтому приложение работает по HTTPS с локальным CA. Игроки один раз ставят сертификат: `http://<LAN-IP>:<порт+1>` → `ca.crt`.

## Переменные окружения (`.env`)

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

## Команды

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

## Проверки

- Бэкенд: `cd apps/api && go build ./... && go vet ./... && gofmt -l . && go test ./...`
- Фронтенд: `cd apps/web && npx tsc --noEmit && npm run lint && npm run build`
- Сквозные сценарии (через WS/REST): регистрация/логин хоста, CRUD квиза, старт комнаты, join игроков, звонок (порядок нажатий), «Правильно/Неправильно» с ретраем, варианты с автоподсчётом, автопереход между раундами, reconnect, сохранение emoji-фона.

## CI и релизы

Автоматическая сборка релизов `.app`/`.dmg` при влитии в основную ветку — см. [releases.md](releases.md).
