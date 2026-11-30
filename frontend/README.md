# Frontend

Каркас фронтенда на Next.js 16+ с App Router. Прикладная логика и страницы намеренно не добавлены.

## Структура

- `src/app` — маршруты и layout App Router.
- `src/components` — общие UI-компоненты.
- `src/lib` — общие клиентские утилиты.
- `public` — статические файлы.

## Установка

```bash
npm install
```

Затем проект можно запустить командой `npm run dev`.

Чтобы запустить frontend вместе с backend из корня репозитория, используйте
`./scripts/dev.sh`. Для этого должны быть настроены `backend/.env` и PostgreSQL.

## Авторизация

По умолчанию браузер обращается к API по адресу `http://localhost:8080`. Для
другого публичного адреса API задайте `NEXT_PUBLIC_API_BASE_URL`; это значение
не является секретом. Backend должен разрешать origin frontend в `CORS_ORIGINS`.

Регистрация и вход отправляют запросы с `credentials: "include"`. Refresh-токен
остаётся только в `HttpOnly` cookie, а access-токен используется только в памяти
страницы и не записывается в `localStorage` или `sessionStorage`.

Файлы загружаются через универсальный multipart API backend размером до 20 МБ.
Аватар — частный случай: после загрузки файла профиль ссылается на его `file_id`.
