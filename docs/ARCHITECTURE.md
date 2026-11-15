# Архитектурные решения (ADR-лог)

Продукт: **видеостриминговый сервис по запросу (VOD)** — пользователи загружают видео, сервис транскодирует их в HLS, другие смотрят в браузере, видят каталог, поиск, лайки и историю просмотров. Live-стриминг — вне MVP (упоминается в записке как направление развития).

## ADR-1. Стиль — микросервисы за API Gateway
Задан в задании; в записке обосновывается сравнением с монолитом, модульным монолитом, SOA, serverless, event-driven (таблица по критериям из SPEC.md). Ключевой аргумент: разные профили нагрузки — CPU-тяжёлое транскодирование и I/O-тяжёлая раздача сегментов масштабируются независимо от каталога и авторизации.

## ADR-2. Состав сервисов
| Сервис | Порт | Ответственность | Хранилище |
|---|---|---|---|
| `gateway` | 8080 | единая точка входа, маршрутизация, проверка JWT, CORS, rate limit, request-id, проброс `X-User-ID` | — |
| `auth` | 8081 | регистрация, логин, refresh, профиль, выдача JWT (RS256), JWKS | PostgreSQL `auth_db` |
| `catalog` | 8082 | метаданные видео, каналы, поиск, лайки, история просмотров, счётчики | PostgreSQL `catalog_db` |
| `media` | 8083 | приём загрузки, очередь транскодирования (ffmpeg → HLS 360p/720p), раздача манифестов/сегментов (presigned URL MinIO) | PostgreSQL `media_db`, MinIO |
| `web` | 5173 (dev) / 80 | SPA: каталог, плеер, загрузка, профиль | — |

Инфраструктурные: PostgreSQL 17 (один инстанс, отдельная БД на сервис), MinIO.

## ADR-3. Database per Service
Сервис ходит только в свою БД. Чужие данные — только через API. В compose/k8s — один инстанс Postgres, но разные БД и пользователи (компромисс ресурсов, фиксируется в записке).

## ADR-4. Аутентификация
`auth` подписывает access-токен (RS256, 15 мин) и refresh (7 дней, хранится хешем в БД). `gateway` проверяет подпись по публичному ключу (JWKS `GET /auth/.well-known/jwks.json`), снимает `Authorization` и передаёт сервисам `X-User-ID`. Внутренние сервисы доверяют gateway (сеть кластера закрыта).

## ADR-5. Асинхронное транскодирование без брокера
Очередь задач — таблица `transcode_jobs` в `media_db`, воркер внутри `media` забирает задачи через `SELECT … FOR UPDATE SKIP LOCKED`. По завершении `media` вызывает внутренний `PATCH /internal/videos/{id}/status` у `catalog`. Брокер (NATS/Kafka) не берём — обосновать в записке как компромисс «простота vs. масштаб»; описать как путь развития.

## ADR-6. Раздача видео
HLS (m3u8 + .ts/.m4s). Сегменты лежат в MinIO; `media` отдаёт манифест, переписывая ссылки сегментов на presigned URL (или проксирует). В записке — CDN как следующий шаг.

## ADR-7. Внешний API
Все маршруты через gateway с префиксом `/api/v1`:
- `/api/v1/auth/*` → auth
- `/api/v1/videos*`, `/api/v1/channels*`, `/api/v1/me/history` → catalog
- `/api/v1/media/*` (upload, stream) → media
Контракты — `api/{auth,catalog,media}.yaml`, общая сводка — `api/gateway.yaml`. Ошибки в формате RFC 9457 (`application/problem+json`).

## ADR-8. Паттерны
MVC (слои handler/service/repository в Go; View — JSON + SPA), API Gateway, Database per Service, Repository, Competing Consumers (воркеры транскодирования), Health Check, Externalized Config. CQRS/DDD — разобрать в записке, применить частично (разделение моделей чтения каталога), без event sourcing.

## ADR-9. Развёртывание
- Локально: `deploy/compose/docker-compose.yml` (`make up`).
- K8s: `deploy/k8s/` — Namespace, Deployment+Service на сервис, StatefulSet Postgres, MinIO, Ingress (nginx) → gateway/web, ConfigMap/Secret, HPA для `media`.
- CI: `Jenkinsfile` — lint → test → build images → push → `kubectl apply`.

## ADR-10. Уточнения по ходу реализации (15.11.2026)
- Каналы как отдельная сущность не вводились: «канал» = автор, фильтр `GET /videos?owner_id=`.
- Раздача HLS: `media` проксирует объекты из MinIO (с поддержкой Range), presigned URL не используются — не нужен внешний адрес хранилища.
- Образ MinIO: `cgr.dev/chainguard/minio` — официальные `minio/minio` больше не публикуются.
- Общий инфраструктурный код вынесен в модуль `services/pkg` (без предметной логики).
- Миграции применяются под advisory lock (несколько реплик стартуют одновременно); ключ JWT для реплик auth — в Secret `auth-jwt`.
- Диаграммы выполнены в PlantUML (в задании указан draw.io) — исходники хранятся как текст.
