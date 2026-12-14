# BuffettFinance (CashCraft) — система аналитики личных трат

Данный проект является синтезом двух дисциплин "Разработка на языке Go" и "Нереляционные базы данных".

Самостоятельный модуль Ledger для одного пользователя. PostgreSQL хранит расходы и бюджеты, Redis 7 ускоряет повторные чтения. HTTP доступен только на локальном интерфейсе для демонстрации без Gateway и авторизации.

## Запуск

Нужны Go 1.27.1 или новее и Docker Compose v2. Из корня репозитория выполните

```sh
docker compose up -d --wait
docker compose exec -T redis redis-cli ping
cd ledger
go run ./cmd/ledger
```

После PONG и записи Redis connected откройте второй терминал в корне репозитория. Порт API — 8080. Таблицы создаются при запуске. Остановка — Ctrl+C в терминале Ledger и затем docker compose down из cashcraft. Том PostgreSQL сохраняется.

| Переменная Ledger | По умолчанию |
|---|---|
| REDIS_ADDR | localhost:6379 |
| REDIS_DB | 0 |
| REDIS_PASSWORD | пусто |
| DATABASE_URL | postgres://postgres:cashcraft@127.0.0.1:55432/cashcraft?sslmode=disable |

Compose предназначен для локальной проверки. Для другого Redis задайте переменные в окружении процесса Go. Используйте отдельную логическую БД для каждого экземпляра с независимыми данными.

## Проверка отчёта

Суммы задаются целыми положительными числами в копейках. Каждый POST добавляет расход. Границы периода включены. На пустой базе пример даёт итог 15000.

```sh
api=http://127.0.0.1:8080/api
curl -fsS "$api/transactions" -H 'Content-Type: application/json' -d '{"category":"food","amount":15000,"date":"2026-10-01"}'
url="$api/reports/summary?from=2026-10-01&to=2026-10-31"
curl -fsS "$url"
curl -fsS "$url"
docker compose exec -T redis redis-cli TTL report:summary:2026-10-01:2026-10-31
sleep 31
curl -fsS "$url"
```

В логе ожидаются cache miss, cache set, cache hit, затем новый cache miss. На промахе выполняется SUM(amount) по категориям. Ответ хранится в JSON 30 секунд. Новые расходы могут появиться в уже закэшированном отчёте с задержкой до 30 секунд.

## Проверка бюджетов

```sh
api=http://127.0.0.1:8080/api
for amount in 50000 70000; do
  curl -fsS "$api/budgets" -H 'Content-Type: application/json' -d '{"category":"food","amount":'$amount'}'
  docker compose exec -T redis redis-cli EXISTS budgets:all
  curl -fsS "$api/budgets"
  curl -fsS "$api/budgets"
  docker compose exec -T redis redis-cli TTL budgets:all
done
```

После успешного upsert выполняется DEL, поэтому EXISTS возвращает 0. Первый GET заполняет кэш на 15 секунд, второй читает готовый список. Пример реального запуска за декабрь сохранён в [demo.log](demo.log).

## Архитектура и тесты

В ledger/internal пакет domain описывает данные. usecase определяет интерфейсы Store и Cache, проверяет входные данные и управляет кэшированием. postgres и cache реализуют интерфейсы, httpapi принимает запросы. cmd/ledger связывает компоненты. При старте требуется успешный PING. Если Redis недоступен во время обработки запроса, чтение продолжается через PostgreSQL. Ошибки записи в кэш попадают в лог.

Из корня репозитория с запущенными контейнерами выполните

```sh
cd ledger
go vet ./...
INTEGRATION=1 go test -race -count=1 ./...
```

Для детектора гонок нужен компилятор C. Без INTEGRATION=1 тесты работают без Redis. Интеграционный тест использует уникальный ключ с TTL в одну секунду. Проверки PostgreSQL через HTTP приведены выше.
