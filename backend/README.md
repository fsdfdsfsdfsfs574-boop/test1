# Backend

Go 1.24+ API с регистрацией, входом и ротацией refresh-токенов. Access-токен —
HS256 JWT со сроком жизни 15 минут; refresh-токен хранится только в `HttpOnly`
cookie и действует 30 дней.

## Local setup

Из корня репозитория оба приложения можно запустить одной командой:

```sh
./scripts/dev.sh
```

Скрипт ожидает уже настроенный `backend/.env` и запущенную PostgreSQL, применяет
все pending migrations и останавливает backend и frontend вместе по `Ctrl+C`.

1. Скопируйте `.env.example` в `.env` и замените `JWT_SECRET` на случайное значение
   длиной не менее 32 символов. Значения в `.env` не коммитятся.
2. Экспортируйте переменные из `.env` в оболочку, например `set -a; source .env; set +a`.
3. Запустите PostgreSQL: `docker compose up -d`. Credentials в `docker-compose.yml`
   предназначены только для локальной разработки; не используйте их в production и
   замените все database credentials перед deployment.
4. Примените миграции: `go run ./cmd/migrate up`.
5. Запустите API: `go run ./cmd/server`.

Чтобы откатить последнюю миграцию, выполните `go run ./cmd/migrate down`.

## Environment

| Variable | Required | Description |
| --- | --- | --- |
| `DATABASE_URL` | Yes | PostgreSQL URL. |
| `JWT_SECRET` | Yes | Секрет HS256, не менее 32 символов. |
| `CORS_ORIGINS` | Yes | Разделённые запятой допустимые origins. |
| `REFRESH_COOKIE_SECURE` | Yes | `true` в HTTPS-окружениях, `false` для локальной разработки. |
| `REFRESH_COOKIE_DOMAIN` | No | Domain refresh-cookie; пустое значение подходит для localhost. |
| `HTTP_ADDR` | No | Адрес сервера, по умолчанию `:8080`. |

## Authentication API

Все ответы об ошибке имеют вид `{ "error": "..." }`.

| Endpoint | Request | Success |
| --- | --- | --- |
| `POST /api/v1/auth/register` | `email`, `username`, `password` | `201` + access JWT и refresh-cookie. |
| `POST /api/v1/auth/login` | ровно один из `email` или `username`, а также `password` | `200` + access JWT и refresh-cookie. |
| `POST /api/v1/auth/refresh` | refresh-cookie | `200` + новый access JWT и новая refresh-cookie. |
| `POST /api/v1/auth/logout` | refresh-cookie | `204` + отзыв текущей refresh-сессии и очистка cookie. |
| `GET /api/v1/profile` | access JWT | `200` + email, username и `avatar_url`, если аватар загружен. |
| `PATCH /api/v1/profile` | access JWT, `username` | `200` + обновлённый профиль. |
| `POST /api/v1/files` | access JWT, multipart-поле `file` | `201` + `id`, URL, MIME-тип и размер файла; до 20 МБ. |
| `GET /api/v1/files/{id}` | access JWT владельца | Содержимое загруженного файла. |
| `PATCH /api/v1/profile/avatar` | access JWT, `file_id` | Выбирает принадлежащий пользователю файл как аватар. |
| `GET /api/v1/profile/avatar` | access JWT | Совместимый shortcut для получения текущего аватара. |
| `GET /api/v1/monitors` | access JWT | `200` + до 50 точек текущего пользователя; query-параметры `limit` (1–100) и `offset` (0+). |
| `POST /api/v1/monitors` | access JWT, `url`, `interval_value` и `interval_unit` (`seconds`, `minutes` или `hours`) | `201` + созданная точка. URL должен быть HTTP или HTTPS. |

Для одной учётной записи можно создать не более 1000 точек. Интервал должен
быть от 5 секунд до 24 часов. URL не может содержать credentials и не может
указывать на localhost или приватный IP-адрес. Проверяющий worker также должен
повторно проверять DNS-результат непосредственно перед запросом и запрещать
redirect на приватные или loopback-адреса.

Успешный JSON-ответ всегда содержит `access_token`, `expires_in` и
`token_type: "Bearer"`. Refresh-токен никогда не включается в JSON.

## Development checks

Запускайте из каталога `backend/`:

```sh
go test ./...
go build ./cmd/server
```

Интеграционный тест репозитория требует отдельной PostgreSQL-базы с уже
применёнными миграциями. Он намеренно запускается только по build tag:

```sh
TEST_DATABASE_URL=postgres://... go test -tags=integration ./internal/persistence
```
