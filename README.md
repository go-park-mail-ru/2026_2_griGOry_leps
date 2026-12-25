# 2026_2_griGOry_leps

Backend-репозиторий проекта «Go&Get» команды «griGOry_leps» — маркетплейс объявлений (C2C).

## Ссылки

- [Доска задач (YouGile)](https://ru.yougile.com/team/82999ec3673c/GOSH4LEEPS)
- [Репозиторий фронтенда](https://github.com/frontend-park-mail-ru/2026_2_griGOry_leps)
- [Макеты в Figma](https://www.figma.com/design/azXAN6gTvGAovlElu3VP3b/GoGET-%E2%80%94-Team-Workspace)
- [Сайт на проде](http://goget.pw:8001)
- [API на проде](http://goget.pw:8000/api/health)

> [!NOTE]
> Сайт открывается только по домену `goget.pw`. По IP фронт загрузится, но запросы
> к API не пройдут: бэк разрешает CORS и cookie только для `http://goget.pw:8001`.

## Участники команды

1. [Тимур Ведмецкий](https://github.com/v0rdYT)
2. [Александр Юнцевич](https://github.com/impduckzzz)
3. [Алиса Никитина](https://github.com/AlisaNikitinaa)
4. [Максим Полтинин](https://github.com/reynyng)

## Менторы

- [Арсений](https://t.me/arseniksk) — _Backend_
- [Лёша](https://t.me/Valekirrr) — _Frontend_
- [Миша](https://t.me/mx1262) — _BD_
- [Даниил](https://t.me/Daniil_Sentery) — _UX/UI_

## Технологический стек

- **Язык:** Go
- **Роутинг:** [gorilla/mux](https://github.com/gorilla/mux)
- **База данных:** PostgreSQL ([pgx](https://github.com/jackc/pgx)), миграции через [goose](https://github.com/pressly/goose) в папке `migrations/`
- **Авторизация:** cookie-сессии
- **Документация API:** OpenAPI ([`openapi.yaml`](openapi.yaml))

## Как работать с задачами

Все задачи, фронтовые и бэковые, ведутся на одной [доске в YouGile](https://ru.yougile.com/team/82999ec3673c/GOSH4LEEPS).

> [!IMPORTANT]
> Название ветки и Pull Request всегда содержат номер задачи (`GOS-###`) —
> это единственное, что связывает код с задачей на доске, так как задача
> и репозиторий живут в разных системах.

1. **Взять задачу.** На доске в YouGile выбрать задачу, назначить на себя, отметить, что взяли в работу

2. **Создать ветку** от `main` с именем `GOS-###`, где `###` — номер задачи:

   ```bash
   git checkout main && git pull
   git checkout -b GOS-12
   ```

3. **Закоммитить** по шаблону `<тип>: <описание>`, типы — в таблице ниже.
   Область в скобках после типа указывать необязательно:

   ```
   feat: добавить регистрацию
   fix: не сбрасывать сессию при обновлении страницы
   refactor(auth): вынести валидацию в отдельный модуль
   ```

4. **Открыть Pull Request** в `main`, когда код готов к ревью.
   Заголовок — по шаблону `GOS-###: description`, например `GOS-12: Регистрация и авторизация`.
   В описании PR — ссылка на задачу в YouGile

5. **Получить апрув** от тимлида/ментора

6. **Влить в `main`** через Merge, задачу в YouGile перевести в «Готово» вручную

## Типы коммитов

> [!NOTE]
> Коммиты ветки попадают в `main` как есть, поэтому от их качества зависит
> читаемость истории проекта. Сверху добавляется merge-коммит с названием Pull Request

| Тип | Когда используется |
|---|---|
| `feat` | новая функциональность |
| `fix` | исправление бага |
| `refactor` | код переписан, поведение не изменилось |
| `style` | форматирование и отступы, логика не тронута |
| `test` | тесты |
| `docs` | документация |
| `chore` | конфиги, зависимости, сборка, CI |

## Установка и запуск проекта

### Системные требования

- [Go](https://go.dev/dl/) 1.26+
- [PostgreSQL](https://www.postgresql.org/download/) 16+
- goose: `go install github.com/pressly/goose/v3/cmd/goose@latest`

### Пошаговая инструкция

1. Клонируйте репозиторий:

   ```bash
   git clone https://github.com/go-park-mail-ru/2026_2_griGOry_leps.git
   cd 2026_2_griGOry_leps
   ```

2. Создайте локальный файл окружения:

   ```bash
   cp .env.example .env
   ```

3. Установите зависимости:

   ```bash
   go mod download
   ```

4. Создайте базу, накатите миграции и тестовые объявления (логин, пароль и имя базы — как в `DATABASE_URL`):

   ```bash
   createdb -U postgres goget
   make migrate-up
   make seed
   ```

   `make seed` запускается один раз: он добавляет продавца `seller@goget.pw` с паролем `Seller123`, двух покупателей и 12 объявлений. Категории и города создают сами миграции.

5. Запустите сервер:

   ```bash
   make run-auth
   make run-ads
   make run-search
   make run-onlineconf
   make run-gateway
   ```

Бэкенд будет доступен на `http://localhost:8080`, проверить можно запросом `curl http://localhost:8080/api/health`.

### Команды

| Команда | Что делает |
|---|---|
| `make run` / `make run-gateway` | запуск gateway, остальные сервисы запускаются отдельно |
| `make run-auth` | запуск аккаунтов и сессий |
| `make run-ads` | запуск объявлений и заказов |
| `make run-search` | запуск поиска |
| `make run-onlineconf` | запуск административного API OnlineConf |
| `make build` | сборка пяти программ в `bin/` |
| `make test` | юнит-тесты, база не нужна |
| `make test-integration` | тесты репозиториев на настоящей базе из `TEST_DATABASE_URL` |
| `make tidy` | обновление `go.mod` и `go.sum` |
| `make migrate-up` | накатить миграции auth и ads (`migrate-up-auth`, `migrate-up-ads`) |
| `make migrate-down-auth`, `make migrate-down-ads` | откатить baseline сервиса: удаляет все его таблицы с данными |
| `make migrate-status` | какие миграции уже применены |
| `make seed` | тестовые аккаунты (`db/seed_auth.sql`) и объявления (`db/seed_ads.sql`) |
| `make coverage` | проверка покрытия кода тестами (в процентном соотношении на весь код) |

## Структура проекта

```
cmd/auth/            аккаунты и сессии
cmd/ads/             объявления и заказы
cmd/search/          HTTP API поиска опубликованных объявлений
cmd/onlineconf/      административный API OnlineConf и CLI выдачи права
cmd/gateway/         общий HTTP-вход
internal/config/     чтение переменных окружения
internal/domain/     модели и ошибки
internal/delivery/   HTTP-обработчики, роутер, мидлвары и интерфейсы usecase
internal/logger/     JSON-логгер (slog) с request_id из контекста
internal/csrf/       выпуск и проверка CSRF-токенов (HMAC)
internal/ratelimit/  ограничение числа запросов с одного IP
internal/usecase/    бизнес-логика и интерфейсы репозиториев
internal/repository/ репозитории на PostgreSQL, транзакции, лог запросов к базе, хранилище файлов
migrations/auth/     схема сервиса auth
migrations/ads/      схема сервиса ads
migrations/legacy/   исторические миграции общей базы, нужны для переноса данных
db/                  описание схемы и тестовые данные (seed_auth.sql, seed_ads.sql)
```
