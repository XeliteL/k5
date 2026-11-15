# Поток — стриминговый сервис

Курсовая работа по дисциплине «Архитектура клиент-серверных приложений»:
**«Разработка и обоснование архитектуры клиент-серверного приложения для стримингового сервиса»**.

Сервис видео по запросу: автор загружает файл, сервис транскодирует его в HLS (360p и 720p),
зрители смотрят в браузере с адаптивным выбором качества.

## Архитектура

Микросервисы за API Gateway, у каждого сервиса своя база данных.

| Сервис | Порт | Назначение |
|---|---|---|
| `gateway` | 8080 | единая точка входа: маршрутизация, проверка JWT, ограничение частоты, CORS |
| `auth` | 8081 | регистрация, вход, токены (RS256), JWKS |
| `catalog` | 8082 | метаданные видео, поиск, лайки, история |
| `media` | 8083 | загрузка, очередь и транскодирование (ffmpeg), раздача HLS |
| `web` | — | SPA на React + TypeScript + Sass |

Подробнее: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md), диаграммы — [docs/diagrams](docs/diagrams),
контракты OpenAPI — [api](api).

## Быстрый старт

Нужны Docker с Compose и `make`.

```sh
make up      # собрать образы и запустить стенд
make e2e     # сквозной сценарий (нужны curl, python3, ffmpeg)
make down    # остановить (make clean — остановить и удалить данные)
```

Приложение: <http://localhost:3000>. API напрямую: <http://localhost:8080/api/v1>.
Консоль MinIO: <http://localhost:9001> (potok / potok-secret).

## Разработка

Нужны Go 1.27+ и Node.js 22+.

```sh
make test     # модульные тесты всех сервисов
make lint     # gofmt, go vet, eslint
make build    # сборка сервисов и клиента
make web-dev  # dev-сервер клиента на http://localhost:5173 (при запущенном стенде)
make help     # все команды
```

Структура сервиса: `cmd/` — точка входа, `internal/handler` — HTTP-контроллеры,
`internal/service` — бизнес-логика, `internal/repository` — доступ к данным, `internal/model` — модели,
`migrations/` — миграции (применяются при запуске). Общий инфраструктурный код — в `services/pkg`.

## Kubernetes

```sh
make k8s                                  # кластер kind + ingress + образы + манифесты
BASE_URL=http://localhost:8088 make e2e   # сквозной сценарий через Ingress
kind delete cluster --name potok          # удалить кластер
```

Скрипт ищет `kind` и `kubectl` в `PATH` и в `./bin`. Манифесты лежат в [deploy/k8s](deploy/k8s)
и применяются к любому кластеру командой `kubectl apply -k deploy/k8s` (предварительно нужен секрет
`auth-jwt` с ключом RSA, см. `scripts/k8s-deploy.sh`). Конвейер CI/CD описан в [Jenkinsfile](Jenkinsfile).

## Документы

```sh
make diagrams   # PNG из PlantUML (в контейнере)
make report     # пояснительная записка: docs/report/*.md → docs/report/build/*.docx и .pdf
make slides     # презентация: docs/report/build/*_презентация.pptx
```

Для PDF и номеров страниц в содержании используется конвертер OnlyOffice Desktop Editors (`x2t`);
без него собирается только `.docx`. Требования к записке — в [docs/SPEC.md](docs/SPEC.md),
ход работы — в [docs/ROADMAP.md](docs/ROADMAP.md).
