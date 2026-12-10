# 2026_2_griGOry_leps

Backend-репозиторий проекта «Go&Get» команды «griGOry_leps» — маркетплейс объявлений (C2C).

## Сервисы и локальный запуск

Локальный запуск пяти backend-сервисов, PostgreSQL и мониторинга из PowerShell: `powershell -ExecutionPolicy Bypass -File .\scripts\start-hw3.ps1` из корня backend при работающем Docker Desktop (Linux containers). [Команды для проверки ДЗ](db/admin/README.md#локальный-запуск-из-powershell).

Gateway принимает валидный `X-Request-Id` (1–64 символа: буквы, цифры, `_`, `-`)
или генерирует новый. Этот ID возвращается во всех ответах, включая ошибки
gateway, и передаётся дальше в сервисы. Клиент ads передаёт ID в auth через
gRPC metadata `x-request-id`. В JSON-логах сервисов он доступен как `request_id`.

Лимиты запросов учитывают IP клиента через `X-Forwarded-For`. Сервисы доверяют
этому заголовку только от адресов из `TRUSTED_PROXY_CIDRS` (список CIDR через
запятую). По умолчанию доверены `127.0.0.1/32,::1/128` для локального gateway;
пустое значение отключает доверие. На сервере задайте точные адреса gateway,
а для самого gateway — адреса внешнего reverse proxy, если он используется.
Не добавляйте в доверенные сети произвольных клиентов. Цепочка проверяется
справа налево до первого недоверенного адреса; gateway заново формирует
заголовок для сервисов. За пределами доверенной сети используется RemoteAddr.
Лимиты остаются на IP: пользователи за одним NAT делят общий лимит.

В корне backend остаются один `go.mod` и `go.sum`. Все команды запускайте
из этого каталога в отдельных терминалах, после запуска PostgreSQL и миграций:

```powershell
go run ./cmd/auth
go run ./cmd/ads
go run ./cmd/search
go run ./cmd/onlineconf
go run ./cmd/gateway
```

Общие настройки берутся из `.env`. `CSRF_SECRET` обязателен и должен совпадать
у auth, ads и onlineconf. Используйте случайный секрет, не публикуйте его в репозитории.

```dotenv
GATEWAY_PORT=8080
AUTH_PORT=8081
AUTH_GRPC_ADDR=127.0.0.1:9091
ADS_GRPC_ADDR=127.0.0.1:9092
ADS_PORT=8082
SEARCH_PORT=8083
ONLINECONF_PORT=8084
AUTH_URL=http://127.0.0.1:8081
ADS_URL=http://127.0.0.1:8082
SEARCH_URL=http://127.0.0.1:8083
ONLINECONF_URL=http://127.0.0.1:8084
FRONTEND_ORIGIN=http://localhost:5173
PUBLIC_URL=http://localhost:8080
COOKIE_SECURE=false
```

Фронтенд: `VITE_API_URL=http://localhost:8080/api`, запуск `npm run dev`.
PUBLIC_URL указывает на gateway, включая ссылки тестовой оплаты.

| Сервис | Данные и операции |
| --- | --- |
| auth | Пользователи, профили, сессии, пароли, подтверждение email, аватары |
| ads | Объявления, фотографии, категории, продавцы и отзывы, адреса доставки, корзина, заказы, оплата |
| search | Поиск опубликованных объявлений через gRPC-вызов в ads |
| onlineconf | Записи OnlineConf (`/v1/entries`, только локально) и административный API с проверкой прав (`/api/onlineconf/admin/*`) |
| gateway | Маршрутизация запросов; бизнес-данных нет |

Gateway направляет `/api/onlineconf` и `/api/onlineconf/*` в onlineconf,
`/api/search` и `/api/search/settings` — в search, операции аккаунта, аватары и `/api/cities` —
в auth, каталог GET /api/listings и остальные прикладные запросы — в ads. Внутренние маршруты /internal/
через gateway недоступны. HTTP-порты auth, ads, search и onlineconf слушают только
127.0.0.1, внешний трафик принимает gateway.

Развёртывание и откат на сервере описаны в [инструкции для systemd](deploy/backend/README.md).
Сбор метрик сервисов и хоста описан в [инструкции по мониторингу](deploy/monitoring/README.md).

Для запроса корзины ads берёт `session_id` из cookie и вызывает
`auth.v1.AuthService/CheckSession` по адресу `AUTH_GRPC_ADDR`.
Auth возвращает ID пользователя и признак подтверждения почты.
Контракт находится в `proto/auth/v1/auth.proto`. После его изменения запустите
`make proto` из корня backend с установленными `protoc`, `protoc-gen-go` и
`protoc-gen-go-grpc`, чтобы обновить Go-код в `internal/gen/auth/v1`.
Таймаут — 1 секунда. Недействительная сессия даёт 401,
недоступность auth — 503, таймаут — 504, некорректный ответ — 502.
CSRF-токен, полученный у auth через gateway, проверяется ads и onlineconf тем же секретом.

`GET /api/search` ищет опубликованные объявления по подстроке в названии и описании
без учёта регистра. Сервис `search` вызывает `ads.v1.AdsService/SearchPublished`
по gRPC. Контракт описан в `proto/ads/v1/search.proto`.

Параметр `q` задаёт текст запроса. Пустой запрос или строка из пробелов возвращает
все активные объявления. Сначала идут самые свежие публикации, а при одинаковой
дате первым идёт объявление с большим ID.

Параметр `limit` задаёт размер страницы (по умолчанию 24, максимум 60), а `offset` —
сколько совпадений пропустить. Например, `GET /api/search?q=телефон&limit=10&offset=10`
возвращает вторую страницу. Поле `total` содержит число совпадений на всех страницах.
Если совпадений нет, сервер отвечает `200 OK` с `items: []` и `total: 0`.

Поиск поддерживает те же фильтры, что и каталог: `category_id`, `city`,
`price_min`, `price_max` и `has_delivery`. Параметр `sort` принимает
`newest`, `price_asc` или `price_desc`. При сортировке `newest` для
следующей страницы можно передать `next_cursor` в параметре `cursor` и
сохранить прежний запрос и фильтры. Курсор используется без `offset`.

### Настройки поиска из OnlineConf

В окружении процесса `search` укажите в `ONLINECONF_SEARCH_SNAPSHOT_URL`
внутренний URL списка записей, например `http://127.0.0.1:8084/v1/entries`.
Поиск добавляет `scope=search` и запрашивает список при запуске,
затем каждые 15 секунд. Пример ответа с процентной раскаткой:

```json
[
  {"id": 1, "scope": "search", "kind": "config", "name": "max_query_length", "value": 100},
  {"id": 2, "scope": "search", "kind": "flag", "name": "price_sort",
   "value": {"rollout_percent": 25, "included_user_ids": [42], "excluded_user_ids": [17]}},
  {"id": 3, "scope": "search", "kind": "config", "name": "search_button_color", "value": "orange"}
]
```

Отсутствующий `max_query_length` оставляет поиск
без лимита. Если ключ задан, его значение — целое положительное число.
Сортировкой в магазине управляет флаг `price_sort` в скоупе `search`.
Другие флаги влияют на продукт после подключения в соответствующем сервисе.
Отсутствующий `price_sort` соответствует включённой сортировке для всех.
Флаг со значением `true` включает сортировку для всех, а `false` выключает.
При процентной раскатке исключение по ID имеет приоритет перед включением, затем
применяется процент. Для проверки в админке используйте ту же функцию,
что и поиск, `onlineconf.Rollout.EnabledFor` с парой `("search", "price_sort")`.
Гостям сортировка по цене доступна при 100%.
Параметр `search_button_color` в скоупе `search` принимает JSON-строку
`"blue"` или `"orange"`. При отсутствии ключа или при неизвестном значении
API возвращает `blue`. У старых записей с неверным типом можно изменить имя
или скоуп, а затем создать запись нужного типа.

При сбое сервис пользуется последним корректным снимком. С настроенным URL
сортировка по цене выключена до первой успешной загрузки. Если URL пуст,
сортировка доступна сразу. Фронт получает значения через
`GET /api/search/settings` с обычной cookie-сессией GoGet.

У auth и ads отдельные базы: `AUTH_DATABASE_URL` и `ADS_DATABASE_URL` (если не заданы, берётся
`DATABASE_URL`, и обе схемы можно держать в одной базе для локальной разработки). Ads не обращается к таблицам
пользователей: имя, аватар, город и телефон он получает у auth через `auth.v1.AuthService/GetUsers`, а роль
модератора — из `CheckSession`. Auth берёт рейтинг продавца у ads через `ads.v1.AdsService/GetSellerStats`;
если ads недоступен, `GET /api/me` отдаёт нулевой рейтинг. Перенос данных продакшена из общей базы
описан в [инструкции по деплою](deploy/backend/README.md#разделение-базы-данных).
Модерация и фоновые задачи заказов выполняются только в ads.
Общие HTTP-запуск и завершение вынесены в internal/platform/httpserver.

Проверки: `go build ./cmd/...`, `go test ./...`, `go vet ./...`.
Перед сдачей проверьте через клиент регистрацию, вход, публикацию объявления,
каталог, корзину другого пользователя, оформление заказа и тестовую оплату.
Публикация и заказ требуют подтверждённого email. Если SMTP не настроен,
ссылки подтверждения выводятся в лог auth.

### Первый администратор OnlineConf

Войдите в GoGet под аккаунтом будущего администратора и возьмите его ID из ответа `GET /api/me`.

**Docker Compose (PowerShell).** На запущенном стенде выполните из корня backend команды ниже. При запросе пароля введите значение `HW3_OPERATOR_PASSWORD` из локального `.env`. CLI подключится к базе `goget_auth` по внутреннему адресу `db` под ролью `goget_access_admin`. Параметры `-e` действуют только для разового контейнера, а `--rm` удаляет его после выхода.

```powershell
$userId = Read-Host 'ID пользователя GoGet'
$password = Read-Host 'Пароль goget_access_admin' -AsSecureString
$previous = $env:PGPASSWORD
try {
    $env:PGPASSWORD = [System.Net.NetworkCredential]::new('', $password).Password
    docker compose run --rm --no-deps -e PGPASSWORD `
        -e 'ONLINECONF_ADMIN_DATABASE_URL=postgres://goget_access_admin@db/goget_auth?sslmode=disable' `
        onlineconf onlineconf grant-admin --user-id $userId
} finally {
    $env:PGPASSWORD = $previous
    $password.Dispose()
}
```

**При запуске с хоста** примените миграции auth (`make migrate-up`), задайте доступный с хоста DSN оператора и подставьте ID вместо `N`:

```bash
go run ./cmd/onlineconf grant-admin --user-id N
```

Команда использует `ONLINECONF_ADMIN_DATABASE_URL` оператора (в прежних установках принимает также `AUTH_DATABASE_URL` или `DATABASE_URL`), выдаёт право и печатает
`granted user N`; при повторном вызове — `user N is already an admin`.
Она идемпотентна. Право выдаётся только существующему аккаунту (внешний ключ на
`user_account`): иначе команда печатает `user N not found` и завершается с кодом 1.

`GET /api/onlineconf/admin/me` использует обычную cookie `session_id` GoGet:
без действующей сессии — 401, без права OnlineConf — 403, с правом —
200 `{"user_id":N}`. Право проверяется в БД на каждом запросе. Для отзыва
удалите строку `DELETE FROM onlineconf_admin WHERE user_id = N` — уже следующий
запрос получит 403. Административный API выдачи и отзыва прав пока отсутствует.

### Модерация объявлений

Примените миграции перед запуском auth и ads. Новые объявления и изменения
действующих объявлений публикуются после одобрения. Автор видит статус и причину
отклонения в личном кабинете и может отправить исправления на повторную проверку.

Оператор БД выдаёт или отзывает роль у любого существующего аккаунта. Например,
для выдачи роли после проверки идентификатора пользователя:

```sql
UPDATE user_account SET is_moderator = true WHERE user_id = 42;
```

Для отзыва поставьте `false`. Сервис проверяет роль при каждом запросе модерации.
В личном кабинете модератора появится пункт «Модерация» (`/profile/moderation`).
Своё объявление должен проверить другой модератор. Фоновая задача ads чистит
неиспользованные фотографии, а решение по объявлению принимает модератор.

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

   | Переменная | Что задаёт | По умолчанию |
   |---|---|---|
   | `GATEWAY_PORT` | порт общего HTTP-входа | `8080` |
   | `ONLINECONF_PORT` | локальный HTTP-порт onlineconf | `8084` |
   | `ONLINECONF_URL` | адрес onlineconf для gateway | `http://127.0.0.1:8084` |
   | `FRONTEND_ORIGIN` | адрес фронта, с которого разрешены запросы (CORS). Должен совпадать с адресом в браузере вплоть до порта | `http://localhost:5173` |
   | `PUBLIC_URL` | адрес бэкенда, который видит браузер. Из него собирается ссылка на тестовую страницу оплаты | `http://localhost:8080` |
   | `DELIVERY_COURIER_PRICE` | цена курьерской доставки в рублях | `390` |
   | `DELIVERY_PICKUP_POINT_PRICE` | цена доставки в пункт выдачи в рублях | `190` |
   | `COOKIE_SECURE` | флаг `Secure` у cookie сессии, `true` только при HTTPS | `false` |
   | `LOG_LEVEL` | минимальный уровень логов: `debug`, `info`, `warn`, `error`. На `debug` в лог пишутся и запросы к базе | `info` |
   | `CSRF_SECRET` | обязательный общий ключ подписи CSRF-токенов для auth, ads и onlineconf | — |
   | `DATABASE_URL` | явно заданный общий DSN для прежних установок | — |
   | `AUTH_DATABASE_URL`, `ADS_DATABASE_URL` | базы сервисов auth и ads; если пусты, берётся `DATABASE_URL`. Сервис onlineconf работает с базой auth | — |
   | `UPLOAD_DIR` | папка для загруженных файлов (аватарок), создаётся сама | `uploads` |
   | `SMTP_HOST` | почтовый сервер для писем сброса пароля. Если не задан, ссылка из письма пишется в лог | — |
   | `SMTP_PORT` | порт почтового сервера: `587` (STARTTLS) или `465` (TLS) | `587` |
   | `SMTP_USER`, `SMTP_PASSWORD` | логин и пароль от почтового ящика | — |
   | `MAIL_FROM` | отправитель писем | `Go&Get <noreply@goget.pw>` |
   | `TEST_DATABASE_URL` | отдельная база для интеграционных тестов; без неё они пропускаются | — |
   | `GOOSE_DRIVER` | драйвер базы для goose | `postgres` |
   | `ONLINECONF_DATABASE_URL` | сервисная роль OnlineConf в базе auth | `AUTH_DATABASE_URL` |
   | `AUTH_MIGRATION_URL`, `ADS_MIGRATION_URL` | DSN владельца для команд миграции и наполнения БД | — |

3. Установите зависимости:

   ```bash
   go mod download
   ```

4. Создайте две базы и сервисные роли по [инструкции администратора](db/admin/README.md). Для учебных данных выполните `make seed` под владельцем после миграций.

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

### Тесты

Юнит-тесты (`make test` или `go test ./...`) используют sqlmock для вызовов репозиториев и работают без PostgreSQL. Хендлеры в `internal/delivery` тестируются с моками usecase из gomock; после изменения интерфейсов в `internal/delivery/usecase.go` моки перегенерируются командой `go generate ./internal/delivery`. Проверки триггеров, ограничений и конкурентных транзакций сохранены в исходных файлах и пропускаются, если не задана `TEST_DATABASE_URL`. Если переменная задана, интеграционные проверки в смешанных файлах выполняются и при обычном запуске тестов.

Для запуска всех проверок БД задайте `TEST_DATABASE_URL` и выполните `make test-integration`: команда также включает сценарии сброса пароля под тегом `integration`. Каждый тест с БД создаёт отдельную схему, применяет SQL-миграции и удаляет схему после завершения. Используйте отдельную тестовую базу:

```bash
createdb -U postgres goget_test
make test-integration
```

В CI такая база поднимается в контейнере, см. `.github/workflows/ci.yml`.

Для запуска всех тестов с покрытием укажите адрес тестовой PostgreSQL в `TEST_DATABASE_URL`
в окружении или в корневом `.env`. Из корня репозитория выполните:

```sh
make coverage
```

Команда `make generate` обновляет код easyjson и моки GoMock. В итоговом профиле покрытия исключены файлы easyjson, protobuf и моки.

Строка `total:` показывает общее покрытие. Откройте `coverage.html` в браузере,
чтобы посмотреть покрытие отдельных файлов.

## API

Все ручки начинаются с `/api`, полное описание — в [`openapi.yaml`](openapi.yaml).

POST/PUT/PATCH/DELETE требуют заголовок `X-CSRF-Token` с токеном из `GET /api/csrf`, иначе 403. Токен привязан к сессии, поэтому после входа, регистрации и выхода его нужно запросить заново.

| Метод | Путь | Что делает |
|---|---|---|
| `GET` | `/api/health` | проверка, что сервер жив |
| `GET` | `/api/csrf` | CSRF-токен для изменяющих запросов |
| `POST` | `/api/register` | регистрация, сразу создаёт сессию |
| `POST` | `/api/login` | вход |
| `POST` | `/api/logout` | выход, удаляет сессию |
| `POST` | `/api/password/forgot` | письмо со ссылкой для сброса пароля, по email или телефону |
| `GET` | `/api/password/reset?token=…` | проверить ссылку из письма, отдаёт email аккаунта |
| `POST` | `/api/password/reset` | новый пароль по ссылке из письма, все сессии завершаются |
| `POST` | `/api/email/verify` | подтвердить почту по ссылке из письма |
| `POST` | `/api/email/verify/resend` | отправить письмо для подтверждения ещё раз |
| `POST` | `/api/email/verify/resend-by-link` | новая ссылка вместо устаревшей, без сессии |
| `DELETE` | `/api/me/email/pending` | отменить смену почты |
| `GET` | `/api/me` | профиль текущего пользователя |
| `PATCH` | `/api/me` | изменить имя, телефон, email, город или «о себе» |
| `PUT` | `/api/me/password` | сменить пароль, остальные сессии завершаются |
| `POST` | `/api/me/avatar` | загрузить аватарку (JPG или PNG до 5 МБ, `multipart/form-data`, поле `file`) |
| `GET` | `/api/listings` | лента объявлений |
| `GET` | `/api/me/listings` | мои объявления во всех статусах и числа для вкладок |
| `GET` | `/api/me/addresses` | мои адреса доставки |
| `POST` | `/api/me/addresses` | добавить адрес, первый сразу становится основным |
| `PATCH` | `/api/me/addresses/{id}` | изменить адрес или сделать его основным |
| `DELETE` | `/api/me/addresses/{id}` | удалить адрес; если он был основным, основным становится самый старый из оставшихся |
| `GET` | `/api/cities?query=…` | поиск города по началу названия |
| `GET` | `/api/sellers/{id}` | публичный профиль продавца |
| `GET` | `/api/sellers/{id}/listings` | активные объявления продавца и его разделы |
| `GET` | `/api/sellers/{id}/reviews` | отзывы о продавце, сводка рейтинга |
| `POST` | `/api/sellers/{id}/reports` | пожаловаться на продавца |
| `GET` | `/api/onlineconf/admin/me` | проверка доступа к OnlineConf, требует права администратора |
| `GET` | `/api/onlineconf/admin/entries?kind=flag&scope=search&name=price` | список записей, все фильтры необязательны |
| `POST` | `/api/onlineconf/admin/entries` | создать конфиг или фича-флаг |
| `PATCH` | `/api/onlineconf/admin/entries/{id}` | обновить имя, скоуп или значение записи |
| `GET` | `/uploads/avatars/{file}` | загруженная аватарка |

Ручки `/api/me*` без действующей cookie сессии отвечают 401. В `avatar_url` приходит путь на сервере API (`/uploads/avatars/…`), полный адрес картинки — origin API плюс этот путь.

Вход, регистрация и ручки пароля ограничены по числу запросов с одного IP. Сверх лимита сервер отвечает 429, в заголовке `Retry-After` — через сколько секунд можно повторить:

| Ручка | Лимит |
|---|---|
| `POST /api/login` | 10 в минуту |
| `POST /api/register` | 5 за 10 минут |
| `POST /api/password/forgot` | 5 за 10 минут |
| `POST /api/password/reset`, `PUT /api/me/password` | 10 за 10 минут, общий счётчик |
| `POST /api/email/verify` | 10 за 10 минут |
| `POST /api/email/verify/resend`, `POST /api/email/verify/resend-by-link` | 5 за 10 минут, общий счётчик, и не чаще раза в минуту на аккаунт |
| `PATCH /api/me` | 20 за 10 минут, а письмо при смене почты — не чаще раза в минуту на аккаунт |
| `POST /api/sellers/{id}/reports` | 5 за 10 минут |

Счётчики хранятся в памяти процесса и сбрасываются при перезапуске. IP берётся из адреса соединения: если поставить перед бэком прокси, нужно будет брать его из `X-Forwarded-For` от доверенного прокси.

После регистрации на почту уходит ссылка `<фронт>/verify-email?token=…`, она действует 30 минут. Пока почта не подтверждена, нельзя публиковать объявления, менять адреса доставки и жаловаться на продавцов — такие запросы получают 403 `email not verified`. Черновики и свои объявления (правка, снятие, удаление) доступны. Если подтверждённую почту меняют в профиле, новая ждёт подтверждения в `pending_email`, а до этого вход и письма работают со старой. Новая ссылка отзывает прежние, а смена или восстановление пароля отменяет смену почты. Ручки, которым нужна подтверждённая почта, подключаются в роутере через `verified(...)`, а не `auth(...)`.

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
