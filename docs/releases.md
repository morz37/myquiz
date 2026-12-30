# Релизы и CI/CD

## Как получить сборку

Готовые релизы публикуются автоматически при влитии в основную ветку (`main`/`master`):

**→ [Список релизов myquiz](https://github.com/morz37/myquiz/releases)** · [последняя версия](https://github.com/morz37/myquiz/releases/latest)

Каждый релиз содержит `.dmg` для macOS (arm64 и x64). Версия подставляется автоматически (см. ниже).

## Пайплайн

Workflow `.github/workflows/release.yml`:

- **Триггер**: push в `main`/`master` (или ручной запуск `workflow_dispatch`).
- **Раннер**: `macos-14`.
- **Шаги**:
  1. вычисление следующей версии из git-тегов и commit-сообщений;
  2. проверки бэкенда (`go vet`, `go test`);
  3. `make web-export` — сборка статического фронта и вшивание в Go;
  4. `make desktop-bin` — универсальный Go-sidecar (arm64 + x86_64);
  5. установка версии в `apps/desktop/package.json` и сборка `.dmg` (`electron-builder`);
  6. публикация GitHub Release с тегом `vX.Y.Z`, авто-нотами и прикреплёнными `.dmg`.
- Если тег для вычисленной версии уже существует — шаг пропускается (идемпотентно при повторных запусках).

## Автоматическое версионирование

Версия = предыдущий тег `vMAJOR.MINOR.PATCH` + bump по [Conventional Commits](https://www.conventionalcommits.org/) с момента последнего тега:

| Коммиты с момента последнего тега | Bump | Пример |
|---|---|---|
| есть `BREAKING CHANGE` или `feat!:`, `fix!:` | **major** | `0.4.2 → 1.0.0` |
| есть `feat:` | **minor** | `0.4.2 → 0.5.0` |
| остальное (fix/chore/docs/…) | **patch** | `0.4.2 → 0.4.3` |

При отсутствии тегов отсчёт начинается с `v0.0.0` → первый релиз `v0.1.0`. Версия имени артефакта совпадает с тегом (`myquiz-<version>-arm64.dmg`).

## Ручная сборка

Локально всё то же собирается командами из [development.md](development.md):

```bash
make desktop   # web-export → универсальный sidecar → .dmg
```

Артефакты: `apps/desktop/dist/myquiz-<version>-arm64.dmg` и `apps/desktop/dist/mac-arm64/myquiz.app`.

## Подпись

Сборка **не подписана** (`identity: null`) и не нотаризована. При первом запуске macOS может предупредить о неизвестном разработчике — открыть можно через «Системные настройки → Конфиденциальность и безопасность → Всё равно открыть».
