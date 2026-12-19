# Развёртывание GoGet на сервере

На сервере работают четыре независимые службы `goget-backend@auth`, `@ads`,
`@search` и `@onlineconf`. `goget-gateway` запускает их при загрузке системы и принимает
внешние запросы на существующем порту `8000`. Сайт и его настройки API
остаются `http://goget.pw:8001` и `http://goget.pw:8000/api`.

| Служба | Локальная проверка |
| --- | --- |
| auth | `127.0.0.1:8081/api/health`; gRPC на `127.0.0.1:9091` |
| ads | `127.0.0.1:8082/api/health`; gRPC на `127.0.0.1:9092` |
| search | `127.0.0.1:8083/api/health` |
| onlineconf | `127.0.0.1:8084/api/health` |
| gateway | `127.0.0.1:8000/api/health`, полный сценарий через `health.sh` |

## Подготовка

Команды выполняются на Linux от `ubuntu`, из `/home/ubuntu/backend`,
с Go из версии в `go.mod`. На сервере нужны `systemd`, `curl`, `jq`,
`flock` и действующий доступ к PostgreSQL.

Рабочим каталогом остаётся `/home/ubuntu/backend`. Сервисы берут секреты
и настройки приложения из существующего `.env`, включая `DATABASE_URL`,
`CSRF_SECRET`, SMTP, `FRONTEND_ORIGIN` и `PUBLIC_URL`. Сохраняйте
путь `UPLOAD_DIR`; по умолчанию это `/home/ubuntu/backend/uploads`.
Файл `/etc/goget/backend.runtime.env` задаёт порты и адреса на сервере.
Эти значения нужно менять вместе с адресами проверок в `health.sh`.
Пустой `GATEWAY_HOST` открывает API на всех интерфейсах. Для изолированного
запуска можно задать `GATEWAY_HOST=127.0.0.1`, отдельную БД и свободные порты.

Перед активацией проверьте версию схемы БД и примените необходимые для
выбранного коммита миграции отдельно. Перед первой активацией OnlineConf
обязательно примените миграции auth (`migrations/auth`: таблицы OnlineConf лежат в базе auth, onlineconf работает с `AUTH_DATABASE_URL`). Активация переключает бинарники
и службы. При запуске onlineconf проверяет доступность своей таблицы
с таймаутом 5 секунд; без миграции сервер не стартует. Откат кода возможен, пока предыдущая версия совместима со схемой.

## API и файлы через Nginx

Включите `deploy/nginx/goget-api.conf` внутри блока `server`,
который раздаёт фронтенд. Конфигурация проксирует `/api/` и `/uploads/`
на gateway c исходным путём и параметрами запроса. Gateway сам выбирает
сервис для API, фото объявлений и аватарок.

```bash
sudo install -D -m 0644 deploy/nginx/goget-api.conf /etc/nginx/goget/goget-api.conf
```

Добавьте `include /etc/nginx/goget/goget-api.conf;` в существующий сайт
или установите готовый блок `server` из GOS-65 во фронтенд-репозитории.

Установите `FRONTEND_ORIGIN` и `PUBLIC_URL` в существующем
`/home/ubuntu/backend/.env` равными публичному адресу сайта.
При включении HTTPS эти параметры выглядят так:

```dotenv
FRONTEND_ORIGIN=https://goget.pw
PUBLIC_URL=https://goget.pw
COOKIE_SECURE=true
```

Адреса указываются без `/api` и без завершающего слеша. Первый используется
для ссылок из писем и возврата после оплаты, второй — для ссылки на тестовую
оплату. Для обособленной проверки по HTTP используйте HTTP-адрес этого стенда
и `COOKIE_SECURE=false`.

После изменения `.env` перезапустите службы через
`sudo systemctl restart goget-backend@{auth,ads,search,onlineconf}.service goget-gateway.service`.
Проверьте публичный адрес через Nginx, затем закройте прямой вход на порт
`8000`, задав `GATEWAY_HOST=127.0.0.1` в `/etc/goget/backend.runtime.env`
и перезапустив gateway. Значение `TRUSTED_PROXY_CIDRS` при локальном Nginx
должно включать loopback. Обычно достаточно значения по умолчанию.

После перехода на HTTPS проверьте `/api/health`, вход и `/api/me`,
запрос с CSRF, загрузку фото и аватарки с открытием возвращённых
`/uploads/...`, ссылку из письма и тестовую оплату. Ссылка оплаты и
возврат в заказ должны использовать новый адрес. `/metrics` и
`/internal/` должны возвращать 404 с публичного адреса.

## Поисковые подсказки на сервере

На сервере с Docker один раз запустите Elasticsearch. Порт `9200` доступен
только с самого сервера, а данные индекса сохраняются в Docker-томе.

```bash
sudo docker run -d --name goget-elasticsearch --restart unless-stopped \
  -p 127.0.0.1:9200:9200 \
  -v goget-elasticsearch-data:/usr/share/elasticsearch/data \
  -e discovery.type=single-node \
  -e xpack.security.enabled=false \
  -e 'ES_JAVA_OPTS=-Xms512m -Xmx512m' \
  docker.elastic.co/elasticsearch/elasticsearch:8.17.4
```

Дождитесь, пока `curl -fsS http://127.0.0.1:9200/` вернёт JSON с версией.
В существующем файле `/home/ubuntu/backend/.env` задайте адрес сервиса:

```dotenv
ELASTICSEARCH_URL=http://127.0.0.1:9200
```

После выкладки версии с подсказками перезапустите `search`. При запуске он
сам создаст индекс и загрузит названия активных объявлений из `ads`.

```bash
sudo systemctl restart goget-backend@search.service
```

Проверьте подсказки через gateway. Возьмите первые три буквы слова
из названия активного объявления. Например, для велосипеда:

```bash
curl -i -G 'http://127.0.0.1:8000/api/search/suggestions' --data-urlencode 'q=вел'
```

Ожидаемый ответ — HTTP 200 и JSON с массивом `items`. Если совпадений
нет, массив будет пустым. При HTTP 503 проверьте доступность Elasticsearch
и журнал синхронизации: `journalctl -u goget-backend@search.service -n 50 --no-pager`.

## Установка служб

Один раз, после получения проверенного коммита:

```bash
sudo install -d -m 0755 /etc/goget /opt/goget/backend/{bin,releases}
sudo install -m 0644 deploy/backend/backend.runtime.env /etc/goget/
sudo install -m 0644 deploy/backend/*.service /etc/systemd/system/
sudo install -D -m 0644 deploy/backend/goget-backend@onlineconf.service.d/10-release.conf \
    /etc/systemd/system/goget-backend@onlineconf.service.d/10-release.conf
sudo install -m 0755 deploy/backend/{activate,health}.sh /opt/goget/backend/bin/
sudo systemctl daemon-reload
```

При следующих изменениях этих файлов повторите установку. Релиз с OnlineConf
меняет службы и оба скрипта, поэтому перед его первой активацией сначала
повторите установку служб: со старыми `activate.sh` и `health.sh` onlineconf не
запустится, проверки пройдут, а `/api/onlineconf/*` будет отвечать 502. Службы сами
перезапускаются через три секунды при выходе процесса. Отдельный перезапуск
одной службы не перезапускает gateway и остальные службы.

## Автодеплой из GitHub Actions

Для PR в `main` CI проверяет код, запускает тесты с PostgreSQL и требует
не меньше 60% покрытия операторов Go. Сгенерированные protobuf, easyjson
и моки исключаются из расчёта. После попадания коммита в `main` эти же
проверки запускаются повторно. Только после их успеха задача `deploy`
собирает пять бинарников и передаёт их на сервер по SSH.

Перед первым автодеплоем установите серверный скрипт из проверенного коммита:

```bash
sudo install -o root -g root -m 0755 deploy/backend/install-release.sh /opt/goget/backend/bin/
```

Установленные `activate.sh`, `health.sh` и каталоги релизов должны быть
под управлением root. Добавьте публичную часть отдельного SSH-ключа
в `authorized_keys` пользователя деплоя. Если у него ещё нет доступа,
разрешите в sudoers запуск только установленного скрипта через `visudo`.
Замените `goget-deploy` на имя пользователя из настройки `DEPLOY_USER`.

```sudoers
goget-deploy ALL=(root) NOPASSWD: /opt/goget/backend/bin/install-release.sh
```

В GitHub откройте **Settings → Environments → production** и задайте:

- Переменные `DEPLOY_HOST` и `DEPLOY_USER` с адресом SSH-сервера и именем пользователя.
- Переменную `DEPLOY_KNOWN_HOSTS` со строкой проверенного ключа SSH-сервера в формате `known_hosts`.
- Секрет `DEPLOY_SSH_KEY` с закрытым ключом пользователя деплоя.

Релиз хранится в `/opt/goget/backend/releases/<SHA>`. После переключения
`activate.sh` проверяет службы и запросы через gateway. Если проверки
не проходят, скрипт возвращает предыдущий релиз, а задача `deploy`
отмечается ошибкой. Ссылка `current` показывает, какой релиз запущен.

Миграции БД применяйте перед выкладкой версии, которая их требует.
При откате восстанавливаются бинарники и службы. Схема БД сохраняет
применённые миграции, поэтому предыдущий релиз должен быть с ней совместим.

## Сборка и переключение версии

Из чистого checkout проверенного коммита:

```bash
release=$(git rev-parse --short=12 HEAD)
build_dir=$(mktemp -d)
go build -trimpath -o "$build_dir/" ./cmd/auth ./cmd/ads ./cmd/search ./cmd/onlineconf ./cmd/gateway
sudo mkdir "/opt/goget/backend/releases/$release"
sudo install -m 0755 "$build_dir"/{auth,ads,search,onlineconf,gateway} "/opt/goget/backend/releases/$release/"
rm -f "$build_dir"/{auth,ads,search,onlineconf,gateway}
rmdir "$build_dir"
sudo /opt/goget/backend/bin/activate.sh "$release"
```

Используйте существующий каталог релиза для повторного включения той же
версии. Если команда сборки завершилась с ошибкой, остановитесь перед
установкой файлов. Для сборки Go на этом сервере может понадобиться
`export PATH="/usr/local/go/bin:$PATH"`.

При первом переключении скрипт останавливает монолитный
`gogetbackend.service`, чтобы освободить порт `8000`. После успешных
проверок он отключает автозапуск монолита и включает автозапуск gateway.
При ошибке запуска, неуспешной проверке или прерывании активации сигналом
`SIGTERM`, `SIGINT` или `SIGHUP` скрипт возвращает прошлый релиз либо
монолит. Для переключения на предыдущий релиз запустите
`activate.sh` с его идентификатором. Для старого релиза без бинарника
`onlineconf` явно укажите `sudo /opt/goget/backend/bin/activate.sh --legacy RELEASE`;
для его ручной проверки используйте `health.sh --legacy`.
Если историческая версия возвращает 501 от заглушки поиска, используйте
`sudo env ALLOW_SEARCH_STUB=1 /opt/goget/backend/bin/activate.sh --legacy RELEASE`
и `ALLOW_SEARCH_STUB=1 /opt/goget/backend/bin/health.sh --legacy`. Обычная активация
требует все пять бинарников и не принимает неполную новую поставку.
При неуспешной активации состав служб и проверок восстанавливается автоматически.
Drop-in `goget-backend@onlineconf.service.d/10-release.conf` пропускает запуск
onlineconf по `ConditionFileIsExecutable`, если в текущем релизе нет его
бинарника, поэтому зависимость gateway не запускает OnlineConf после отката и
перезагрузки. Для auth, ads и search условия нет: без бинарника служба падает.

Если после первого успешного переключения нужно вручную вернуться к
сохранённому монолиту, выполните на сервере:

```bash
sudo systemctl disable --now goget-gateway.service
sudo systemctl stop goget-backend@{auth,ads,search,onlineconf}.service
sudo systemctl enable --now gogetbackend.service
curl -fsS http://127.0.0.1:8000/api/health
```

## Разделение базы данных

До этого релиза auth и ads работали с одной базой `goget`. Теперь у каждого сервиса своя база:
`AUTH_DATABASE_URL` (аккаунты, сессии, города) и `ADS_DATABASE_URL` (объявления, заказы, отзывы,
адреса, категории). Если переменная не задана, сервис берёт `DATABASE_URL`. Перенос выполняется один раз,
с коротким простоем, до `activate.sh` нового релиза.

1. Создайте две пустые базы. Роль в URL должна быть суперпользователем: копирование отключает триггеры
   через `session_replication_role`, скрипт проверяет это до остановки служб. `pg_dump` должен быть не старше
   сервера. На сервере нужны `goose`, `psql` и `pg_dump`. Флаг `SKIP_SERVICES=1` только для тестов:
   с работающими службами выгрузки auth и ads берутся из разных снимков.
2. Исходная база должна быть на версии goose 20 (`make migrate-status` на старом релизе).
3. Из каталога `/home/ubuntu/backend` с новым checkout запустите от root:

   ```bash
   sudo SOURCE_DATABASE_URL=... AUTH_DATABASE_URL=... ADS_DATABASE_URL=... deploy/backend/split-db.sh
   ```

   Скрипт сначала проверяет версию исходной базы и пустоту целевых, затем останавливает gateway и службы
   (и монолит, если он запущен), делает `pg_dump -Fc` в `/var/backups/goget`, применяет
   `migrations/auth` и `migrations/ads`, копирует данные без срабатывания триггеров, выставляет
   последовательности и сверяет число строк, последовательности и ссылки ads на пользователей auth.
4. При успехе скрипт печатает строки для `.env` (пароли скрыты). Запишите их, выпустите релиз
   по разделу выше и запустите `activate.sh`.
5. При ошибке скрипт очищает целевые базы и запускает остановленные службы. Исходная база не меняется.

Откат: верните прежний `DATABASE_URL` в `.env` и запустите `activate.sh` с идентификатором прошлого
релиза. Всё, что записали в новые базы после переключения, при откате теряется: исходная база
актуальна только на момент остановки служб.

Повторный запуск `split-db.sh` на заполненных целевых базах завершается ошибкой и ничего не меняет.

## Проверки и журналы

```bash
/opt/goget/backend/bin/health.sh
systemctl status goget-backend@{auth,ads,search,onlineconf}.service goget-gateway.service
sudo systemctl restart goget-backend@search.service
journalctl -u goget-backend@search.service -n 50 --no-pager
```

`health.sh` проверяет каждый сервис напрямую, а через gateway проверяет
запросы к PostgreSQL, вызов auth по gRPC из ads и onlineconf (в том числе данные продавца в карточке объявления)
и вызов ads по gRPC из поиска.
При автоматическом откате к предыдущему релизу допустим `501` от старой
заглушки поиска.

## Первый администратор OnlineConf

После миграции 16 выдайте право пользователю GoGet. `N` — поле `id` ответа
`GET /api/me`, а не ID сессии. Команда идемпотентна; для несуществующего
аккаунта она печатает `user N not found` и завершается с кодом 1.
CLI сам загружает `.env` из рабочего каталога.
Команда не требует `CSRF_SECRET`, поскольку выполняется локально:

```bash
cd /home/ubuntu/backend
/opt/goget/backend/current/onlineconf grant-admin --user-id N
```

Успех: `granted user N`; повтор: `user N is already an admin`, код выхода 0.
Ошибка аргументов или БД — код 1; неизвестная подкоманда — код 2.
С действующей сессией, но без права `/api/onlineconf/admin/me` возвращает 403.
Для отзыва удалите строку `onlineconf_admin` с нужным `user_id`; право
проверяется при каждом запросе и не кешируется.

Регрессионные проверки скриптов без systemd и PostgreSQL:
`python3 deploy/backend/deploy_test.py` (нужен Python 3). Тесты используют
временные каталоги и подменяют системные команды.
