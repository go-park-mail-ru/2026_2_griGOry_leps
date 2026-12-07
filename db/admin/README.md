# ДЗ 3. Администрирование PostgreSQL в GoGet

## Локальный запуск из PowerShell

Включите Docker Desktop в режиме Linux containers, откройте PowerShell в корне backend и выполните:

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\start-hw3.ps1
```

Для первой сборки нужны интернет и свободные порты 18080 и 9090. Скрипт сохраняет заполненные значения в `.env`. Для пустых полей он переносит значения из `.env.hw3`, если они там есть. Для каждого недостающего пароля БД и ключа CSRF стенда он генерирует отдельное случайное значение. Сохраните этот файл для повторных запусков. Compose поднимает PostgreSQL 18, запускает Goose и выдачу прав из `db/admin`, загружает учебные данные один раз, запускает пять бинарников backend и Prometheus. Для установки используется Unix-сокет администратора. Приложения подключаются с отдельными SCRAM-логинами по закрытой сети Docker. PostgreSQL слушает интерфейсы контейнера (`*`), порт БД на хосте не опубликован. Gateway и Prometheus доступны через loopback хоста. Загруженные фото и данные БД сохраняются в именованных томах.

```powershell
docker compose ps -a
Invoke-RestMethod http://127.0.0.1:18080/api/categories
docker compose logs auth ads onlineconf | Select-String 'database connected'
docker compose stats
```

У `setup` ожидается `Exited (0)`. При повторном запуске скрипт также проверяет поиск через gRPC и ожидает пять целей UP в Prometheus. С готовым файлом секретов тот же состав контейнеров запускается из любого терминала командой `docker compose up --build -d`.

В отдельном окне того же каталога создайте нагрузку. В Docker Stats смотрите CPU %, память и изменение двух счётчиков NET I/O (принято / отправлено). На http://127.0.0.1:9090/targets пять целей должны перейти в UP. В интерфейсе Prometheus выполните `sum(rate(goget_http_requests_total{job="gateway"}[1m]))` для просмотра входящих запросов в секунду.

```powershell
$end = (Get-Date).AddSeconds(70)
while ((Get-Date) -lt $end) { $null = Invoke-RestMethod http://127.0.0.1:18080/api/categories }
```

Для проверок SQL ниже откройте административную сессию в контейнере либо войдите по TCP под сервисной ролью. Пароль для второго подключения находится в локальном `.env` под именем `HW3_ADS_PASSWORD`.

```powershell
docker compose exec --user postgres db psql -X -d goget_ads
docker compose exec db psql -X -h 127.0.0.1 -U goget_ads -d goget_ads -W
```

После проверок долгого запроса и блокировок создайте отчёт по текущему журналу и скопируйте его из контейнера:

```powershell
$logFile = docker compose exec -T --user postgres db psql -XAt -d postgres -c "select current_setting('data_directory') || '/' || pg_current_logfile()"
docker compose exec -T --user postgres db pgbadger -f stderr --prefix '%t [%p]: user=%u,db=%d,app=%a,client=%h ' -o /tmp/hw3-report.html $logFile.Trim()
docker compose cp db:/tmp/hw3-report.html ./hw3-report.html
docker compose down
```

`down` останавливает стенд и сохраняет тома. Для следующего запуска используйте ту же команду PowerShell. Дальше приведены настройки пулов, SQL для проверки и порядок ручной установки на Linux.

## Развёртывание и нагрузка

Пять бинарников Go (модуль Go 1.26), один экземпляр каждого. Для учебного запуска все процессы и один экземпляр PostgreSQL 18 находятся на одной машине. Auth и OnlineConf работают с базой `goget_auth`, Ads — с `goget_ads`. Gateway маршрутизирует HTTP, Search вызывает Ads по gRPC и читает настройки через HTTP. Пулы есть только у Auth, Ads и OnlineConf. Драйвер pgx v5 через stdlib реализует интерфейс `database/sql`.

Рабочее предположение для учебного каталога — обычные чтения до 500 мс, запись или поиск до 2 с, крайний бюджет HTTP 5 с. Внешнего SLA и измерений промышленной нагрузки нет. Для каждого из трёх процессов предполагаем до шести конкурирующих операций с БД и два дополнительных соединения для всплеска или фоновой работы. Один пул на процесс создаётся при старте в `repository.NewPool`. Максимум и число сохраняемых простаивающих соединений равны 8. В простое соединение закрывается через 30 минут, через час оно переоткрывается для обновления соединений долгоживущего процесса.

На один кластер: 3 × 8 = 24 соединения приложения, 2 мигратора (по одному на базу), 1 оператор OnlineConf, 2 диагностические сессии, 8 свободных обычных слотов и 3 слота суперпользователя = 40. Лимит каждой сервисной роли 10 оставляет место для двух диагностических подключений к одному сервису. Перед увеличением числа реплик пересчитать суммарный бюджет. Занятый пул ставит запрос в ожидание до освобождения соединения или отмены контекста. Обычные HTTP-маршруты ограничены 5 с, у поиска есть также дедлайн gRPC. Загрузка аватара и фото объявления обходит HTTP-таймаут: после чтения файла обработчик даёт операции 5 с, включая ожидание соединения. Каждый фоновый проход обработки заказов Ads получает отдельные 5 с и отменяется при остановке службы. Серверный statement_timeout действует только после передачи SQL в PostgreSQL.

## Распределение прав

| Роль | Объекты и операции |
|---|---|
| goget_auth | Читает аккаунты и города, регистрирует пользователей, обновляет поля профиля и пароля, ведёт сессии, токены сброса и подтверждения почты. Поле is_moderator доступно для чтения. |
| goget_ads | Читает категории и отзывы, редактирует объявления, фото и адреса, ведёт корзины и заказы, добавляет просмотры, избранное, решения модерации и жалобы. Триггеры объявлений пишут историю цен и статусов. |
| goget_onlineconf | CRUD настроек, запись и чтение истории, проверка членства в списке администраторов приложения. |
| goget_access_admin | Ручная команда выдачи доступа записывает пользователя в onlineconf_admin. Лимит 1 соответствует одному оператору. |

Точные привилегии перечислены в соседних SQL-файлах. Генерируемые ключи используют IDENTITY; обычный INSERT получает ключ без прямого вызова nextval. Владельцем объектов остаётся учётная запись миграций. Для новой таблицы добавьте в соответствующий файл GRANT на операции из репозитория и примените файл после миграции. При удалении ранее выданного права включите явный REVOKE в обновление. Проверки ниже выполняются на тестовых данных.

## Проверки приложения, ролей и пула

```bash
api=http://127.0.0.1:18080    # для Docker Compose
# api=http://127.0.0.1:8080   # Для запуска через make run-gateway
curl -fsS "$api/api/cities"
curl -fsS "$api/api/categories"
for value in Xiaomi "O'Brien" "' OR '1'='1"; do
  curl -fsSG "$api/api/listings" --data-urlencode "q=$value" | jq .total
done
seq 150 | xargs -P6 -I{} curl -fsS -o /dev/null "$api/api/categories"
```

С seed-данными три поиска вернули 1, 0 и 0. В `internal/repository/ad_repo_queries.go` поиск по заголовку использует `strpos(lower(a.title),lower($1))`. Текст и значения идут отдельно из репозитория через pgx. Сортировка выбирается из поддерживаемых приложением значений и реализована статическими CASE; фильтры, курсор и LIMIT передаются параметрами. SQL остальных репозиториев также написан вручную. Статические фрагменты объединяются в Go из констант. HTTP-обработчики проверяют числа, диапазоны пагинации и значения сортировки. Образец для произвольных текстовых полей — `user_queries.go` и параметры при вызове из `user.go`.

В отдельной сессии администратора во время нагрузки:

```sql
SELECT datname, usename, state, count(*) FROM pg_stat_activity
 WHERE usename IN ('goget_auth','goget_ads','goget_onlineconf') GROUP BY 1,2,3;
SELECT name, setting, sourcefile, pending_restart FROM pg_settings
 WHERE name IN ('max_connections','listen_addresses','superuser_reserved_connections',
 'logging_collector','log_destination','log_min_duration_statement','log_rotation_age',
 'log_rotation_size','shared_preload_libraries','auto_explain.log_min_duration');
SELECT line_number, database, user_name, address, auth_method, error FROM pg_hba_file_rules;
```

Под `goget_ads` в базе `goget_ads` выполните проверки по отдельности:

```sql
SELECT current_user, current_database();
SELECT name FROM category ORDER BY category_id LIMIT 1;
CREATE TABLE hw3_denied(id int);  -- ожидается отказ 42501
SHOW statement_timeout;
SHOW lock_timeout;
SELECT pg_sleep(3);              -- отмена по statement_timeout, 57014
```

Для проверки блокировки в первой сессии выполните `BEGIN; SELECT pg_advisory_xact_lock(93172);`. Во второй сессии goget_ads той же базы выполните `SELECT pg_advisory_xact_lock(93172);` и получите 55P03. В первой завершите `ROLLBACK;`. Значение 300 мс ограничивает ожидание занятой записи, 1500 мс оставляет часть бюджета операции в 2 с на приложение и сеть. Ролевые настройки действуют при каждом входе, в том числе после обновления пула. Брошенная транзакция закрывается после 30 с простоя. Ошибку PostgreSQL получает драйвер, трассировщик пишет предупреждение, транзакционная обёртка откатывает изменения, обработчик возвращает ошибку операции. Сам запрос автоматически не повторяется.

## Логи, планы и статистика

Collector сохраняет текстовые журналы в `log` внутри каталога данных. Порог 250 мс — половина принятого бюджета обычного чтения; такой же порог планов позволяет сопоставить план и запись о длительности. auto_explain использует выборку 100% и оценки планировщика. Ротация раз в сутки или при 10 МБ даёт отдельные файлы по дням и ограничивает размер файла при всплеске. Параметры запросов отключены в обычном журнале, ошибках и auto_explain. Для отчёта используйте журналы тестового экземпляра с синтетическими данными.

```sql
-- goget_ads, в отдельной сессии после HTTP-нагрузки
SELECT category_id,name FROM category,pg_sleep(0.35) ORDER BY category_id LIMIT 1;
-- Администратор, база goget_ads
SELECT pg_current_logfile(), current_setting('data_directory');
SELECT calls, query FROM pg_stat_statements
 WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database())
 AND userid='goget_ads'::regrole ORDER BY calls DESC LIMIT 10;
```

Прочитайте путь из `pg_current_logfile()` относительно каталога данных. Найдите строки с `permission denied`, `canceling statement`, `duration:` и `plan:`. Соберите HTML под пользователем, которому доступны файлы журнала:

```bash
pgbadger -f stderr --prefix '%t [%p]: user=%u,db=%d,app=%a,client=%h ' \
  -o report.html "$PGDATA"/log/postgresql-*.log
```

[Отчёт pgBadger по реальному тестовому журналу](pgbadger.html). Проверка на PostgreSQL 18.2 и pgBadger 13.4: запрос с категорией занял 369 мс, план появился при 354 мс, в отчёте присутствуют текст запросов и отказ в создании таблицы. После 150 из 150 успешных параллельных HTTP-ответов в pg_stat_statements был 151 вызов чтения категорий с учётом первого одиночного запроса. В снимке pg_stat_activity были две сессии Ads и по одной Auth и OnlineConf.

## Мониторинг

Для системных служб Ubuntu установите drop-in в каждую из пяти служб и в службу экземпляра PostgreSQL. Нужны Linux с cgroup и поддержкой BPF IPAccounting. Имя PostgreSQL указывает на процесс кластера с дочерними процессами. Выполните на выделенном учебном сервере:

```bash
units=(goget-gateway goget-backend@{auth,ads,search,onlineconf} postgresql@18-main)
for unit in "${units[@]}"; do
  sudo install -D -m644 deploy/monitoring/hw3-accounting.conf \
    "/etc/systemd/system/$unit.service.d/30-hw3-accounting.conf"
done
sudo systemctl daemon-reload
sudo systemctl restart postgresql@18-main
sudo systemctl restart goget-backend@{auth,ads,search,onlineconf} goget-gateway
go run ./deploy/monitoring "${units[@]}"
```

Строка для каждой службы показывает CPU (% одного ядра), память cgroup (МиБ), входящий и исходящий IP-трафик (байт/с). Снимайте значения до и во время нагрузки. Для RPS запустите [штатный Prometheus проекта](../../deploy/monitoring/README.md). В Prometheus или Grafana выполните `sum(rate(goget_http_requests_total{job="gateway"}[1m]))` — это входящие HTTP-запросы в секунду на границе приложения. Внутренние вызовы можно посмотреть отдельно через `sum by(job)(rate(goget_http_requests_total[1m]))`. Для изменения графика при интервале сбора 15 с повторяйте нагрузку не менее минуты:

```bash
end=$((SECONDS+75))
while (( SECONDS < end )); do
  seq 60 | xargs -P6 -I{} curl -fsS -o /dev/null "$api/api/categories"
done
```

### Контрольное измерение

При обращениях к `/api/categories` счётчик gateway вырос с 1 до 1801. В первом двухсекундном интервале до нагрузки скрипт показал 0,0% CPU и 0 Б/с у всех служб. Ниже один снимок во время нагрузки. Запрос к категориям обслуживают gateway, Ads и PostgreSQL.

| Служба | CPU, % одного ядра | Память, МиБ | Вход, Б/с | Выход, Б/с |
|---|---:|---:|---:|---:|
| Gateway | 56,9 | 8,8 | 5 716 786 | 5 739 512 |
| Ads | 58,7 | 14,0 | 3 677 285 | 5 421 183 |
| Auth | 0,0 | 7,6 | 0 | 0 |
| Search | 0,0 | 2,8 | 0 | 0 |
| OnlineConf | 0,0 | 7,3 | 0 | 0 |
| PostgreSQL | 9,8 | 83,2 | 77 411 | 3 536 032 |

В отдельной серии из 480 HTTP-запросов Prometheus 3.5 вернул 9,966 запроса/с для указанного PromQL с окном 1 минута. На локальном стенде интервал сбора уменьшали до 2 с.

На PostgreSQL 18 проверены `make migrate-up migrate-status seed` на двух пустых Unicode-базах, создание аккаунта и объявления под рабочими ролями внутри транзакций с откатом, выдача доступа оператором и отсутствие прав INSERT на onlineconf_admin у HTTP-службы. После наполнения получились 3 аккаунта и 12 объявлений. Прошли `go test ./...` и интеграционные тесты `go test -tags=integration -count=1 ./internal/repository` на Linux с отдельной тестовой базой.
