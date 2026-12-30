# myquiz

[![Release](https://github.com/morz37/myquiz/actions/workflows/release.yml/badge.svg)](https://github.com/morz37/myquiz/actions/workflows/release.yml)
[![Releases](https://img.shields.io/badge/releases-list-blue)](https://github.com/morz37/myquiz/releases)
[![Platform](https://img.shields.io/badge/platform-macOS-black)](#скачать)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8)](https://go.dev)
[![Next.js](https://img.shields.io/badge/Next.js-16-black)](https://nextjs.org)

Self-hosted онлайн-квиз в реальном времени, в стиле Kahoot/Quizizz и «Своей игры», с дизайном, вдохновлённым PS5.

Ведущий создаёт квиз, запускает комнату и получает ссылку + QR-код. Игроки подключаются с телефонов: вводят ник, делают селфи-аватар и играют в реальном времени. Ведущий управляет игрой со своего «пульта», а на большом экране показывается общая доска и вопрос.

Проект полностью локальный: одно macOS-приложение (Electron) со встроенным Go API, SQLite-базой и медиа на диске. Никаких внешних сервисов — фронтенд собирается в статический экспорт и отдаётся тем же Go-сервером с одного origin.

## Возможности

**Ведущий**
- Аккаунт, личный кабинет и редактор квизов (раунды → категории → вопросы, медиа с кропом).
- Типы раундов: «Своя игра», «Вопросы с вариантами», «Напиши правильный ответ».
- Пульт управления + отдельный «общий экран» для проектора; таблица ответов по ходу вопроса.

**Игрок**
- Вход по ссылке/QR: ник + селфи-аватар с камеры.
- Realtime-игра: кнопка «Ответить» (кто первый), варианты или текстовый ввод.
- Рейтинг (можно отключить), reconnect без потери очков.

**Дизайн и персонализация**
- Анимированный фон (частицы + лучи), эффекты по результатам ответа, тёмная/светлая тема, адаптив.
- **Emoji-фон карточки результата** — игрок выбирает до 3 эмодзи, фон применяется к карточке его ответа на общем экране.
- **Маски селфи** — случайное геометрическое искажение в стиле Photo Booth, запекается в аватар.

## Скачать

Готовые сборки публикуются автоматически при влитии в основную ветку (версия по [Conventional Commits](docs/releases.md#автоматическое-версионирование)):

**→ [Все релизы](https://github.com/morz37/myquiz/releases) · [Последняя версия](https://github.com/morz37/myquiz/releases/latest)**

В каждом релизе `.dmg` для macOS (arm64 и x64). Сборка не подписана — см. [releases.md](docs/releases.md#подпись).

## Быстрый старт

Требования: Go 1.27+, Node 20+.

```bash
make dev        # разработка: API :8080 + web :3000
make seed       # тестовый ведущий: test / test1234
make desktop    # приложение macOS: полная сборка .dmg
```

Подробнее: [development.md](docs/development.md).

## Документация

| Документ | Содержание |
|---|---|
| [docs/architecture.md](docs/architecture.md) | Стек, слои backend, realtime-хаб, конечный автомат, auth/cookie |
| [docs/gameplay.md](docs/gameplay.md) | Игровые режимы и флоу |
| [docs/api.md](docs/api.md) | HTTP API и WebSocket-протокол |
| [docs/data-model.md](docs/data-model.md) | Схема SQLite |
| [docs/media.md](docs/media.md) | Хранение и раздача медиа |
| [docs/frontend.md](docs/frontend.md) | Структура фронтенда, камера, emoji-фон |
| [docs/development.md](docs/development.md) | Запуск, сборка, env, команды, проверки |
| [docs/releases.md](docs/releases.md) | CI/CD и версионирование |
| [docs/limitations.md](docs/limitations.md) | Ограничения |

## Структура

```
apps/
├─ api/       # Go backend (embed фронта, REST + WS, SQLite, медиа)
├─ web/       # Next.js frontend (static export)
└─ desktop/   # Electron-обёртка (.app / .dmg)
docs/         # документация
Makefile      # команды разработки и сборки
```

Полное дерево — в [docs/architecture.md](docs/architecture.md) и [docs/frontend.md](docs/frontend.md).
