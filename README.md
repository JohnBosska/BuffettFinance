# BuffettFinance — система аналитики личных трат

Данный проект является синтезом двух дисциплин "Разработка на языке Go" и "Нереляционные базы данных".

Автор — Иван Шевцов (@JohnBosska).

Google Таблицы → HTTP Gateway → gRPC Auth и Ledger → PostgreSQL 16 и Redis 7.
Каждый пользователь видит собственные бюджеты и расходы. Публично доступные методы ограничены проверкой работоспособности, регистрацией и входом.

[OpenAPI 3](openapi.json) · [Контракт gRPC](rpc/finance.proto) · [Apps Script](sheets/Code.gs) · [Лог Redis](demo.log)

## Запуск из корня репозитория

Нужны Docker Compose v2, OpenSSL и shell. Для первого запуска создайте .env один раз. Сохраните его при обновлении. В существующем томе пароль PostgreSQL остаётся прежним.

```sh
test -f .env || (umask 077; sed "s/^JWT_SECRET=.*/JWT_SECRET=$(openssl rand -hex 32)/;s/^POSTGRES_PASSWORD=.*/POSTGRES_PASSWORD=$(openssl rand -hex 20)/" .env.example >.env)
docker compose up -d --build --wait
docker compose ps
curl -fsS http://127.0.0.1:8080/ping
```

Ожидается `{"status":"ok"}`. Остановка — `docker compose down`. Том pgdata сохраняется. При обновлении первой версии остановите отдельный бинарник Ledger на 8080 и укажите прежний пароль PostgreSQL в .env. Старые анонимные строки сохраняются с пустым owner и недоступны вновь созданным аккаунтам.

Compose загружает HTTP_PORT, POSTGRES_PASSWORD (буквы и цифры для URL), JWT_SECRET (от 32 байт), REDIS_ADDR, REDIS_DB и REDIS_PASSWORD из окружения. Внутренние адреса и DATABASE_URL передаются процессам через environment. Вне Compose параметры клиента Redis по умолчанию — localhost:6379, база 0, пароль отсутствует. Наружу опубликован только Gateway на 127.0.0.1.

## Проверка API

Запускайте команды последовательно в одном терминале. Для извлечения JWT нужен Python 3. Пример создаёт новый аккаунт. Логин содержит от 3 до 64 латинских букв, цифр и символов ._-, пароль — 10–72 байта. JWT действует час.

```sh
base=http://127.0.0.1:8080
credentials=$(printf '{"login":"demo_%s","password":"%s"}' "$(openssl rand -hex 5)" "$(openssl rand -hex 20)")
curl -fsS -H 'Content-Type: application/json' -d "$credentials" "$base/auth/register" >/dev/null
token=$(curl -fsS -H 'Content-Type: application/json' -d "$credentials" "$base/auth/login" | python3 -c 'import json,sys;print(json.load(sys.stdin)["token"])')
auth="Authorization: Bearer $token"
curl -i -H "$auth" -H 'Content-Type: application/json' -d '{"category":"food","amount":300000}' "$base/api/budgets"
curl -fsS -H "$auth" "$base/api/budgets"
curl -i -H "$auth" -H 'Content-Type: application/json' -d '{"date":"2026-12-14","category":"food","amount":45000,"description":"Lunch"}' "$base/api/transactions"
curl -fsS -H "$auth" "$base/api/transactions"
curl -i -H "$auth" -H 'Content-Type: application/json' -d '{"date":"2026-12-15","category":"food","amount":260000}' "$base/api/transactions"
url="$base/api/reports/summary?from=2026-12-01&to=2026-12-31"
curl -fsS -H "$auth" "$url"
curl -fsS -H "$auth" "$url"
docker compose logs --tail 20 ledger
```

Суммы в API и CSV — целые копейки. Лимит действует каждый календарный месяц, без бюджета ограничений нет. Успешная запись даёт 201. Последняя трата в примере получает 409, итог остаётся 45000, доля бюджета — 15%. Даты включены. Для нескольких месяцев знаменатель равен текущему лимиту, умноженному на число затронутых календарных месяцев. Для категории без лимита процент отсутствует.

Ошибки имеют вид `{"error":"invalid budget"}`. Невалидные данные дают 400, отсутствие JWT — 401, конфликт — 409, внутренняя ошибка — 500, недоступный gRPC-сервис — 503.

### CSV

```sh
curl -fsS -H "$auth" "$base/api/transactions/export.csv" -o transactions.csv
printf 'date,category,amount,description\n2026-12-16,food,5000,Tea\nbad,food,10,Test\n' | curl -fsS -H "$auth" -H 'Content-Type: text/csv' --data-binary @- "$base/api/transactions/import.csv"
```

UTF-8, запятые, обязательная строка заголовков, до 1 МиБ на запрос. Каждая успешная запись фиксируется отдельно. В ответе imported и errors с номером записи (заголовок — 1). Повторный импорт создаёт новые расходы. При открытии чужих CSV в табличном редакторе импортируйте текстовые поля как текст.

## Google Таблицы и демонстрация

1. Apps Script нужен внешний HTTPS. Для временной демонстрации с тестовыми данными откройте отдельный терминал и выполните `ssh -o ServerAliveInterval=30 -R 80:127.0.0.1:8080 nokey@localhost.run`. Используйте выданный HTTPS-адрес до закрытия сессии. Сервис туннеля завершает TLS. Для постоянной работы используйте собственный сервер с HTTPS.
2. В пустой Google Таблице откройте «Расширения → Apps Script». Вставьте [Code.gs](sheets/Code.gs), сохраните, выберите setup, запустите и разрешите доступ к текущей таблице и внешним запросам. Функция создаст три листа с примерами и не затронет существующие одноимённые листы. Обновите страницу.
3. В меню BuffettFinance выберите «Подключить демо», введите HTTPS-адрес без /api. Создаётся временный по назначению аккаунт со случайным паролем, доступ к нему заканчивается с JWT. Для постоянного аккаунта используйте «Войти по JWT» и токен из /auth/login. Свойства пользователя хранят URL и токен. Не публикуйте личные данные и токен в ячейках.
   Если туннель изменил адрес, выберите «Сменить адрес Gateway». Вводите только адрес из вашего терминала, поскольку на него отправляется текущий JWT. После успешной проверки бюджета новый адрес будет сохранён. При недоступности туннеля скрипт повторяет только GET. Перед повторной отправкой расхода проверьте, не прошла ли запись.
4. На листе «Бюджеты» выделите вторую строку и нажмите «Отправить строку». Повторите на листе «Расходы». Статус изменится на «Сохранено». Для следующей траты заполните новую строку. Суммы на листах в рублях.
5. На листе «Отчёт» проверьте даты в A2 и B2 и выберите «Обновить отчёт». Для примера с продуктами получите 450 ₽ из 3 000 ₽ и 15%. При повторном чтении ранее рассчитанного периода учитывайте TTL.

## Архитектура и Redis

- gateway проверяет JSON и JWT, определяет владельца по подписанному sub, вызывает gRPC и сопоставляет ошибки HTTP.
- auth регистрирует пользователей, проверяет bcrypt и подписывает JWT HS256.
- ledger/internal/domain содержит правило лимита, usecase — сценарии и интерфейсы. postgres и cache реализуют адаптеры. Ledger применяет [миграции Goose](ledger/internal/postgres/migrations) до запуска gRPC. Записи одного аккаунта сериализуются транзакционной advisory-блокировкой PostgreSQL. Категория уникальна в пределах владельца, бюджет обновляется через upsert.
- Только Ledger обращается к Redis через go-redis/v9. Ключи имеют префикс user:&lt;id&gt;: для изоляции. Сводка report:summary:&lt;from&gt;:&lt;to&gt; хранится в JSON 30 секунд, budgets:all — 15 секунд. После успешного изменения бюджета выполняется DEL списка. Изменения в ранее рассчитанном отчёте видны после истечения TTL. При ошибке чтения Redis после запуска используется PostgreSQL.
- В примере выше первый GET вызывает cache miss → SUM по категориям → cache set, второй — cache hit. Через 31 секунду GET снова вызывает промах. Для просмотра ключей при пустом пароле выполните `docker compose exec -T redis redis-cli --scan`. При пароле добавьте `--askpass` к redis-cli.

## Тестирование

В корне проекта с Go 1.27.1+, компилятором C и работающим Compose выполните

```sh
go vet ./...
go test -race -count=1 -coverprofile=cover.out ./...
go tool cover -func=cover.out
python3 tests/smoke.py
node tests/sheets.js
```

smoke.py создаёт два демонстрационных аккаунта, проверяет изоляцию, JWT, 8 конкурентных списаний, CSV и отчёт. sheets.js проверяет Code.gs с имитацией Google-объектов и настоящим Gateway, требует Node.js и curl. Для отдельного теста Redis на доступном локальном порту используйте `INTEGRATION=1 REDIS_ADDR=localhost:6379 go test -count=1 ./ledger/internal/cache`. В Compose Redis доступен только внутри сети контейнеров.
