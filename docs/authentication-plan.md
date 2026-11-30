# Аутентификация пользователей с GORM и PostgreSQL

## Summary

Использовать **GORM v2** с PostgreSQL-драйвером `gorm.io/driver/postgres` как ORM. Он покрывает модели, уникальные индексы, контекст и транзакции, необходимые для безопасной ротации refresh-сессий; при этом версия схемы останется в явных SQL-миграциях, а не в `AutoMigrate`. GORM поддерживает транзакционное выполнение операций, а его документация отдельно рекомендует версионируемые миграции по мере роста проекта. [GORM transactions](https://gorm.io/docs/transactions.html), [GORM migrations](https://gorm.io/docs/migration.html)

## Key changes

- Создать HTTP-сервер и маршруты:
  - `POST /api/v1/auth/register` — принимает `email`, `username`, `password`; создаёт пользователя и сразу возвращает access JWT с `expires_in`, устанавливая refresh-cookie.
  - `POST /api/v1/auth/login` — проверяет email или username и пароль; возвращает ту же пару токенов.
  - `POST /api/v1/auth/refresh` — читает refresh-cookie, атомарно заменяет сессию и возвращает новый access JWT с `expires_in`, устанавливая новую cookie.
- Подключить `gorm.io/gorm` и `gorm.io/driver/postgres`; создать и настроить GORM connection pool из `DATABASE_URL`.
- Описать ORM-модели пользователей и refresh-сессий в persistence-слое, с UUID, уникальными индексами для нормализованных email/username, внешним ключом сессии на пользователя и индексами для поиска активного refresh-токена.
- Использовать `db.Transaction(...)` при регистрации и при refresh-ротации: отзыв текущей сессии и создание новой должны либо выполниться вместе, либо быть отменены.
- Создать явные нумерованные SQL-миграции в `migrations/` и запускать их отдельной командой/утилитой; `AutoMigrate` не использовать в runtime.
- Разделить transport, auth service и GORM repositories в `internal/`; `cmd/server` отвечает только за конфигурацию, GORM-подключение и wiring.
- Подписывать access JWT алгоритмом HS256 из обязательной переменной окружения; включать `sub`, `iat`, `exp` и JWT ID. Срок access JWT — 15 минут.
- Генерировать случайные refresh-токены, хранить только их хеш и устанавливать срок действия 30 дней. При refresh старый токен немедленно отзывается, новая сессия сохраняется транзакционно.
- Хешировать пароли bcrypt; валидировать email, username и пароль минимум из 8 символов. Email и username уникальны, email сравнивается без учёта регистра.
- Устанавливать refresh-cookie как `HttpOnly`, `SameSite=Lax`; `Secure`, домен и CORS origins настраивать через окружение.
- Добавить `.env.example`, README и `docker-compose.yml`, который поднимает только PostgreSQL с persistent volume и healthcheck. API запускается локально.

## Implementation tasks

### Foundation and configuration

- [x] Выбрать и добавить зависимости: GORM v2, PostgreSQL-драйвер, JWT-библиотеку, bcrypt и инструмент запуска SQL-миграций.
- [x] Создать конфигурацию приложения, читающую `DATABASE_URL`, JWT secret, адрес HTTP-сервера, параметры refresh-cookie, CORS origins и режим `Secure` из окружения.
- [x] Валидировать обязательные переменные окружения при старте; не запускать сервер с пустым JWT secret или некорректными значениями сроков/URL.
- [x] Подключить GORM к PostgreSQL, настроить пул соединений и корректное закрытие SQL-подключения при остановке приложения.
- [x] Создать отдельную CLI-команду или утилиту для применения и отката SQL-миграций; не вызывать `AutoMigrate` в сервере.

### Database schema and persistence

- [x] Добавить нумерованную reversible-миграцию `users`: UUID primary key, исходные и нормализованные email/username, bcrypt password hash и timestamps.
- [x] Добавить уникальные индексы на нормализованные email и username.
- [x] Добавить нумерованную reversible-миграцию `refresh_sessions`: UUID primary key, ссылка на пользователя, хеш токена, время истечения, время отзыва и timestamps.
- [x] Добавить внешний ключ и индексы, необходимые для поиска активной refresh-сессии по хешу токена и очистки/поиска сессий пользователя.
- [x] Описать GORM-модели и repository-интерфейсы для пользователей и refresh-сессий, не раскрывая детали GORM сервисному слою.
- [x] Реализовать GORM-репозитории: поиск пользователя по нормализованному email или username, создание пользователя, создание/поиск/отзыв refresh-сессии.
- [x] Реализовать транзакционные операции регистрации и ротации refresh-сессии; преобразовать конфликты уникальности БД в доменные ошибки.

### Authentication domain and security

- [x] Реализовать валидацию входных данных: корректный email, допустимый username и пароль длиной не менее 8 символов.
- [x] Хешировать пароль bcrypt при регистрации и безопасно сравнивать его при входе.
- [x] Нормализовать email и username до проверки уникальности и поиска пользователя.
- [x] Реализовать генерацию криптографически случайного refresh-токена, его одностороннее хеширование для БД и срок жизни 30 дней.
- [x] Реализовать выпуск HS256 access JWT с `sub`, `iat`, `exp`, `jti` и временем жизни 15 минут.
- [x] Реализовать auth service для регистрации, входа и refresh-ротации; при refresh отозвать текущую сессию и создать новую в одной транзакции.
- [x] Определить доменные ошибки для валидации, конфликта пользователя, неверных учётных данных и невалидного/истёкшего/отозванного refresh-токена.

### HTTP API

- [x] Создать HTTP-сервер, маршрутизацию с префиксом `/api/v1` и graceful shutdown.
- [x] Реализовать `POST /api/v1/auth/register` с JSON-проверкой тела запроса и ответом `access_token`, `expires_in`, `token_type: "Bearer"`.
- [x] Реализовать `POST /api/v1/auth/login` с аутентификацией по email или username и тем же форматом ответа.
- [x] Реализовать `POST /api/v1/auth/refresh`, читающий refresh-token только из cookie и возвращающий новый access JWT.
- [x] Устанавливать refresh-cookie с `HttpOnly`, `SameSite=Lax`, конфигурируемыми `Secure` и domain, путём и `Max-Age`/`Expires` согласно TTL сессии.
- [x] Согласовать единый формат JSON-ошибок и корректные HTTP-статусы для ошибок валидации, конфликта, неверной аутентификации и refresh-токена.
- [x] Настроить CORS только для origins из окружения, с поддержкой credentials для refresh-cookie.
- [x] Собрать зависимости в `cmd/server`, сохранив transport, сервис и persistence в отдельных пакетах `internal/`.

### Documentation and local environment

- [x] Добавить безопасный `.env.example` со всеми требуемыми переменными и примерами значений без секретов.
- [x] Добавить `docker-compose.yml`, запускающий только PostgreSQL с persistent volume и healthcheck.
- [x] Обновить backend README: подготовка окружения, запуск PostgreSQL, применение/откат миграций, запуск API и описание auth endpoints.

### Verification

- [x] Написать unit-тесты auth service: регистрация, вход, ошибки валидации, конфликт уникальности и неверный пароль.
- [x] Написать интеграционные тесты GORM-репозиториев с PostgreSQL: уникальные индексы, создание пользователя и атомарная refresh-ротация.
- [x] Написать HTTP-тесты register/login/refresh: access JWT, `expires_in`, атрибуты cookie и единый формат ошибок.
- [x] Проверить сценарии истёкшего, повторно использованного и подменённого refresh-токена.
- [x] Проверить claims и TTL access JWT и refresh-сессии.
- [x] Запустить `go test ./...` и `go build ./cmd/server` из `backend/`.

## Test plan

- Unit-тесты auth service с подменяемыми repository-интерфейсами: регистрация, вход, ошибки валидации, конфликт уникальности и неверный пароль.
- Интеграционные тесты GORM repositories с PostgreSQL: уникальные индексы, создание пользователя и транзакционная ротация refresh-сессии.
- HTTP-тесты register/login/refresh: access JWT, `expires_in`, параметры refresh-cookie, устаревший/повторно использованный/подменённый refresh-токен.
- Проверка claims и времени жизни JWT, формата JSON-ошибок, `go test ./...` и `go build ./cmd/server`.

## Assumptions

- Ответ register/login: `access_token`, `expires_in`, `token_type: "Bearer"`; refresh-токен не включается в JSON.
- В scope не входят подтверждение email, восстановление/смена пароля, logout и middleware защиты прикладных маршрутов.
- Docker Compose запускает только PostgreSQL; миграции и Go API запускаются локально.
