# CollabSpace

**CollabSpace** — backend-платформа для совместной работы над документами в общих рабочих пространствах. Проект разрабатывается на Go и исследует практические задачи backend engineering: аутентификацию, управление доступом, работу с PostgreSQL и Redis, конкурентный доступ к данным и real-time взаимодействие.

> Учебный pet-проект для изучения production-oriented backend-разработки. Находится в активной разработке.

## Основные возможности

### Реализовано

- Регистрация пользователей и вход по email и паролю.
- Хранение паролей в виде хешей.
- JWT-аутентификация на основе RS256.
- Access tokens с ограниченным временем жизни.
- Refresh token rotation с обнаружением повторного использования токенов.
- Отзыв refresh token family при выходе из аккаунта или обнаружении повторного использования.
- HttpOnly cookie-сессии с подписанной CSRF-защитой для браузерных клиентов.
- Получение профиля текущего пользователя.
- Создание приглашений в рабочее пространство, принятие приглашения и отзыв неиспользованного приглашения.
- CRUD документов в рабочих пространствах с optimistic locking по версии.
- WebSocket-события изменений документов и Redis-based presence для подключённых участников.
- PostgreSQL-схема для пользователей, рабочих пространств, участников и документов.
- Подключение PostgreSQL и Redis.
- Docker Compose для локального окружения.
- NGINX reverse proxy для HTTP API и WebSocket-соединений.
- OpenAPI-спецификация HTTP API и интерактивный Swagger UI.
- Healthcheck и readiness endpoints.
- Автоматические тесты и CI pipeline.

### В разработке

- Выделение realtime-компонента в отдельный сервис при появлении архитектурной необходимости.

## Технологический стек

| Технология | Назначение |
|---|---|
| Go | Backend |
| PostgreSQL | Основное постоянное хранилище |
| Redis | Pub/Sub и временные данные для realtime-сценариев |
| pgx / pgxpool | Работа с PostgreSQL |
| go-redis | Redis client |
| JWT / RS256 | Аутентификация |
| Docker / Docker Compose | Контейнеризация и локальное окружение |
| NGINX | Reverse proxy для HTTP API и WebSocket |
| OpenAPI / Swagger UI | Контракт API и интерактивная документация |
| golang-migrate | Миграции базы данных |
| GitHub Actions | CI |
| slog | Структурированное логирование |

**Планируемая технология:** gRPC. Она будет добавлена при появлении соответствующей задачи.

## Архитектура

На текущем этапе проект построен как **modular monolith**. Это позволяет разделять ответственность между функциональными модулями, сохраняя простоту разработки и эксплуатации одного приложения.

```text
.
├── cmd/
│   └── api/                  # Точка входа приложения
├── internal/
│   ├── config/               # Конфигурация приложения
│   ├── features/
│   │   ├── auth/             # Refresh token lifecycle
│   │   ├── documents/        # Документы и optimistic locking
│   │   ├── workspaces/       # Workspace, приглашения и участники
│   │   └── users/            # Пользователи и бизнес-логика
│   ├── platform/
│   │   ├── auth/             # JWT infrastructure
│   │   ├── csrf/             # Подписанные CSRF-токены
│   │   ├── database/         # PostgreSQL connection pool
│   │   ├── realtime/         # Redis Pub/Sub и presence
│   │   └── redis/            # Redis client
│   └── transport/
│       └── http/             # HTTP server, handlers, middleware
├── migrations/               # SQL migrations
├── nginx/                    # Reverse proxy и WebSocket routing
├── docs/                     # OpenAPI-контракт API
├── .github/workflows/        # CI workflows
├── Dockerfile
├── docker-compose.yml
├── Makefile
└── go.mod
```

### Основные архитектурные решения

- **Modular monolith:** функциональные области изолированы внутри одного приложения.
- **PostgreSQL как source of truth:** постоянные данные хранятся в реляционной базе.
- **Redis как вспомогательная инфраструктура:** подключён на базовом уровне; дальнейшее применение предусмотрено для realtime-функциональности.
- **Разделение слоёв:** HTTP transport, бизнес-логика, репозитории и инфраструктура не смешиваются в одном слое.
- **Миграции:** изменения схемы базы данных версионируются и применяются последовательно.

## Аутентификация

Для управления сессиями используется пара токенов.

| Параметр | Access token | Refresh token |
|---|---|---|
| Формат | JWT | Opaque random token |
| Алгоритм | RS256 | CSPRNG |
| Срок жизни | 15 минут | 30 дней |
| Хранение | На стороне клиента | SHA-256 hash в PostgreSQL |
| Назначение | Доступ к защищённым API | Получение новой пары токенов |

Refresh tokens используют **rotation**: при обновлении старый токен помечается использованным, а вместо него создаётся новый. Повторное использование уже использованного токена приводит к отзыву всей связанной token family.

JWT подписывается приватным RSA-ключом, а проверяется публичным. Access token не является зашифрованным: его claims доступны для чтения, поэтому чувствительные данные в них не помещаются.

## HTTP API

Текущая версия API предоставляет следующие endpoints:

| Метод | Endpoint | Назначение | Доступ |
|---|---|---|---|
| `GET` | `/health` | Проверка работоспособности процесса | Public |
| `GET` | `/ready` | Проверка готовности PostgreSQL и Redis | Public |
| `POST` | `/api/v1/auth/register` | Регистрация пользователя | Public |
| `POST` | `/api/v1/auth/login` | Вход: токены в JSON или HttpOnly cookies | Public |
| `GET` | `/api/v1/auth/csrf` | Выдача CSRF-токена и контекстной cookie для браузерного входа | Public |
| `POST` | `/api/v1/auth/refresh` | Обновление пары токенов | Public |
| `POST` | `/api/v1/auth/logout` | Отзыв refresh token family | Public |
| `GET` | `/api/v1/users/me` | Получение профиля текущего пользователя | Bearer token |
| `POST` | `/api/v1/workspaces` | Создание workspace | Bearer token; создатель становится owner |
| `GET` | `/api/v1/workspaces` | Список workspace текущего пользователя | Bearer token |
| `GET` | `/api/v1/workspaces/{workspaceID}` | Получение workspace | Bearer token; участник workspace |
| `PUT` | `/api/v1/workspaces/{workspaceID}` | Изменение названия workspace | Bearer token; owner/admin |
| `DELETE` | `/api/v1/workspaces/{workspaceID}` | Удаление workspace, его документов, участников и приглашений | Bearer token; owner |
| `POST` | `/api/v1/workspaces/{workspaceID}/invitations` | Создание приглашения с ролью `admin`, `editor` или `viewer` | Bearer token; owner/admin workspace |
| `POST` | `/api/v1/workspace-invitations/accept` | Принятие приглашения по токену | Bearer token; email аккаунта должен совпадать с приглашением |
| `DELETE` | `/api/v1/workspaces/{workspaceID}/invitations/{invitationID}` | Отзыв приглашения, которое ещё не приняли | Bearer token; owner/admin workspace |
| `PUT` | `/api/v1/workspaces/{workspaceID}/members/{userID}` | Изменение роли участника на `admin`, `editor` или `viewer` | Bearer token; owner/admin workspace с ограничением по уровню роли |
| `DELETE` | `/api/v1/workspaces/{workspaceID}/members/{userID}` | Удаление участника из workspace | Bearer token; owner/admin workspace; owner защищён от удаления |
| `POST` | `/api/v1/workspaces/{workspaceID}/documents` | Создание документа | Bearer token; owner/admin/editor |
| `GET` | `/api/v1/workspaces/{workspaceID}/documents` | Список документов workspace | Bearer token; любой участник |
| `GET` | `/api/v1/workspaces/{workspaceID}/documents/{documentID}` | Получение документа | Bearer token; любой участник |
| `PUT` | `/api/v1/workspaces/{workspaceID}/documents/{documentID}` | Изменение заголовка и содержимого с `expected_version` | Bearer token; owner/admin/editor |
| `DELETE` | `/api/v1/workspaces/{workspaceID}/documents/{documentID}?expected_version=N` | Удаление документа с проверкой версии | Bearer token; owner/admin/editor |
| `GET` | `/api/v1/workspaces/{workspaceID}/documents/{documentID}/live` | WebSocket-соединение для snapshot, обновлений и presence-событий | Bearer token; участник workspace |
| `GET` | `/api/v1/workspaces/{workspaceID}/documents/{documentID}/presence` | Список подключённых пользователей документа | Bearer token; участник workspace |

Токен приглашения возвращается только при создании. В PostgreSQL хранится его SHA-256-хеш; срок действия приглашения — семь дней. При принятии токена пользователь добавляется в workspace с назначенной ролью в одной транзакции.

Нельзя повторно приглашать пользователя, который уже состоит в workspace, или создавать второе активное приглашение на тот же email. Приглашения с истёкшим сроком, уже принятые, отозванные или предназначенные текущим участникам не принимаются; конфликт приглашения возвращается как `409 Conflict`.

Документы начинают с версии `1`. Каждый успешный `PUT` увеличивает версию; клиент передаёт прочитанную версию в `expected_version`. Если документ уже менялся, API отвечает `409 Conflict`, и клиент может перечитать актуальное состояние. Viewer может читать документы, но не создавать, менять или удалять их.

Права в workspace разделены по ролям:

- **owner** может переименовать или удалить workspace, приглашать пользователей с любой доступной ролью и управлять участниками;
- **admin** может переименовать workspace, приглашать editor/viewer, менять роли и удалять editor/viewer, но не может назначить, изменить или удалить admin;
- **editor** может создавать, изменять и удалять документы;
- **viewer** может читать workspace, список участников и документы.

Все участники могут читать workspace, его список участников и документы. Удаление workspace удаляет связанные документы, членства и приглашения.

Realtime-клиент подключается к `.../live` с Bearer token в HTTP-заголовке и получает `document.snapshot`. Для изменения отправляет JSON-сообщение с `type: "update"`, `title`, `content` и `expected_version`. Сервер рассылает `document.updated`, `conflict`, `presence.joined` и `presence.left` через Redis Pub/Sub. Presence обновляется heartbeat-ом и автоматически истекает, если соединение пропало без штатного закрытия.

HTTP API и WebSocket доступны через NGINX. Он передаёт HTTP-запросы приложению и проксирует WebSocket upgrade для маршрутов рабочих пространств, сохраняя исходный `Host` и передавая `X-Forwarded-*` заголовки. Порт API напрямую на хост не публикуется; локальный вход в приложение доступен через `HTTP_PORT` (по умолчанию `8080`).

OpenAPI-контракт описывает HTTP endpoints, схемы запросов и ответов, Bearer-аутентификацию, cookie-сессии и CSRF-заголовок. Swagger UI доступен по адресу `http://localhost:8080/docs/`. Форматы WebSocket-событий описаны в этом README, поскольку Swagger UI предназначен для интерактивной работы с HTTP API.

Для защищённых endpoints используется заголовок:

```http
Authorization: Bearer <access_token>
```

API-клиенты могут продолжать передавать `Authorization: Bearer <access_token>` и refresh token в JSON body запросов refresh/logout. Для браузера доступен cookie-режим: сначала запросите `GET /api/v1/auth/csrf`, затем отправьте полученный `csrf_token` в `X-CSRF-Token` и укажите `X-Auth-Mode: cookie` при входе или регистрации. Сервер установит access и refresh tokens в HttpOnly cookies и вернёт только новый CSRF-токен. Для последующих изменяющих запросов браузер автоматически отправляет cookies, а клиент должен передавать актуальный CSRF-токен в `X-CSRF-Token`. Refresh и logout в cookie-режиме также требуют этот заголовок; после refresh токен CSRF ротируется. Cookie имеют `SameSite=Lax`; CSRF-токен подписан сервером и связан с отдельной HttpOnly cookie. WebSocket-подключения с cookie-сессией дополнительно проверяют `Origin`.

## Локальный запуск

### Требования

- Go 1.27.3+
- Docker и Docker Compose
- OpenSSL
- Make
- golang-migrate
- golangci-lint

### 1. Клонирование репозитория

```bash
git clone https://github.com/bidmybl/collab-space.git
cd collab-space
```

### 2. Настройка окружения

```bash
cp .env.example .env
```

Укажи `POSTGRES_PASSWORD` в `.env` и сгенерируй секрет CSRF:

```bash
openssl rand -hex 32
```

Сохрани результат в `CSRF_SECRET`. Локальный Docker Compose использует `COOKIE_SECURE=false`, поскольку API доступен по HTTP. В окружении с HTTPS установи `COOKIE_SECURE=true`; тогда cookies получают префикс `__Host-` и атрибут `Secure`.

### 3. Генерация JWT-ключей

```bash
mkdir -p secrets

openssl genpkey \
  -algorithm RSA \
  -out secrets/jwt_private.pem \
  -pkeyopt rsa_keygen_bits:2048

openssl pkey \
  -in secrets/jwt_private.pem \
  -pubout \
  -out secrets/jwt_public.pem
```

Приватный ключ не должен попадать в Git. Каталог `secrets/` исключён из репозитория.

### 4. Запуск приложения

```bash
LOCAL_UID=$(id -u) LOCAL_GID=$(id -g) docker compose up -d --build
```

Docker Compose поднимет PostgreSQL и Redis, применит миграции, запустит API и откроет вход через NGINX.

После запуска API будет доступен по адресу:

```text
http://localhost:8080
```

Входящие запросы принимает NGINX; API доступен внутри Docker Compose сети. Чтобы изменить локальный порт, задай `HTTP_PORT` в `.env`. При настройке TLS на reverse proxy установи `COOKIE_SECURE=true`, чтобы браузерные cookies использовали атрибут `Secure`.

Проверить состояние приложения:

```bash
curl http://localhost:8080/health
curl http://localhost:8080/ready
```

### 5. Остановка

```bash
docker compose down
```

Для остановки с удалением persistent volume PostgreSQL:

```bash
docker compose down -v
```

**Внимание:** `-v` удаляет данные базы, сохранённые в Docker volume.

## Миграции

Для управления миграциями используется `golang-migrate`.

```bash
make migrate-up
make migrate-down
make migrate-version
```

Создание новой миграции:

```bash
make migrate-create name=create_something
```

Каждая миграция состоит из двух файлов:

```text
00000X_name.up.sql
00000X_name.down.sql
```

## Тестирование и качество кода

Локальный quality-check запускается одной командой:

```bash
make test
```

Она выполняет:

1. `go fmt ./...`
2. `go mod tidy`
3. `go vet ./...`
4. `golangci-lint run ./...`
5. `go test ./...`
6. `go test -race ./...`

Интеграционные тесты используют PostgreSQL и Redis. Для тестовой базы данных необходимо настроить `TEST_DATABASE_URL` в `.env` и применить миграции:

```bash
make migrate-test-up
```

GitHub Actions дополнительно запускает форматирование, статический анализ, тесты с race detector и сборку приложения. Workflow срабатывает при push в `main` и при создании Pull Request в `main`.

## Roadmap

- [x] Базовая архитектура Go-приложения
- [x] Конфигурация приложения
- [x] PostgreSQL connection pool
- [x] Redis client
- [x] Базовая схема PostgreSQL
- [x] Регистрация и аутентификация пользователей
- [x] JWT RS256
- [x] Refresh token rotation и reuse detection
- [x] HTTP middleware и защищённый endpoint профиля
- [x] Docker Compose и API healthchecks
- [x] SQL migrations
- [x] Unit и integration tests
- [x] GitHub Actions CI
- [x] CRUD рабочих пространств
- [x] Изменение ролей участников и их удаление
- [x] RBAC для workspace, участников, приглашений и документов
- [x] Создание, принятие и отзыв приглашений в workspace
- [x] CRUD документов
- [x] Версионирование и защита от перезаписи устаревшей версией
- [x] WebSocket transport
- [x] Redis Pub/Sub и presence
- [x] Real-time синхронизация документов
- [x] NGINX reverse proxy
- [x] OpenAPI specification и Swagger UI
- [ ] Отдельный realtime gateway при необходимости
- [ ] Observability и deployment

---

**Status:** Active development  
**Repository:** [github.com/bidmybl/collab-space](https://github.com/bidmybl/collab-space)
