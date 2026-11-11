# Order Service API

Backend-сервис заказов на Go. Первый этап итогового проекта: предметная модель,
бизнес-логика, HTTP REST API, структурированное логирование, Swagger-документация
и модульные тесты.

Данные хранятся в памяти приложения. Внешняя БД, миграции, JWT и Docker в текущую
версию не входят.

## Возможности

- создание заказа с валидацией позиций;
- автоматический расчёт итоговой стоимости;
- получение одного заказа и списка заказов;
- смена статуса с проверкой допустимых переходов;
- хранение и выдача истории изменения статусов;
- in-memory-репозиторий, безопасный для конкурентного использования;
- структурированные JSON-логи с `request_id`;
- middleware логирования запросов и восстановления после паники;
- единый формат ошибок;
- Swagger UI и OpenAPI-спецификация;
- table-driven unit-тесты бизнес-логики, покрытие `service` — 100%.

## Требования

- Go 1.22 или выше;
- Git (для клонирования репозитория).

## Запуск

```bash
go mod tidy
go run ./cmd/api
```

Сервер по умолчанию слушает `:8080`. Адрес можно изменить переменной окружения:

```bash
HTTP_ADDR=127.0.0.1:9090 go run ./cmd/api
```

Проверка доступности:

```bash
curl http://localhost:8080/health
```

Ответ:

```json
{"status":"ok"}
```

## API

Базовый путь для заказов: `/api/v1/orders`.

| Метод | Путь | Назначение | Успешный код |
|---|---|---|---:|
| GET | `/health` | Проверка доступности сервиса | 200 |
| POST | `/api/v1/orders` | Создание заказа | 201 |
| GET | `/api/v1/orders` | Получение списка заказов | 200 |
| GET | `/api/v1/orders/{id}` | Получение заказа | 200 |
| PATCH | `/api/v1/orders/{id}/status` | Изменение статуса | 200 |
| GET | `/api/v1/orders/{id}/history` | Получение истории статусов | 200 |

### Создание заказа

```bash
curl -X POST http://localhost:8080/api/v1/orders \
  -H 'Content-Type: application/json' \
  -d '{
    "items": [
      {"name": "Keyboard", "quantity": 2, "price": 500000}
    ]
  }'
```

Ответ `201 Created`:

```json
{
  "id": 1,
  "items": [
    {"name": "Keyboard", "quantity": 2, "price": 500000}
  ],
  "total_price": 1000000,
  "status": "new",
  "created_at": "2026-11-11T18:21:09.261703074Z"
}
```

`price` — целое число в минимальных денежных единицах (например, в копейках).
`total_price` рассчитывается как сумма `price × quantity` по всем позициям.

### Изменение статуса

```bash
curl -X PATCH http://localhost:8080/api/v1/orders/1/status \
  -H 'Content-Type: application/json' \
  -d '{"status": "processing"}'
```

### История статусов

```bash
curl http://localhost:8080/api/v1/orders/1/history
```

```json
[
  {"status": "new", "changed_at": "2026-11-11T18:21:09.261703074Z"},
  {"status": "processing", "changed_at": "2026-11-11T18:21:09.306658976Z"}
]
```

## Статусы и переходы

Допустимые статусы:

- `new` — начальный статус нового заказа;
- `processing`;
- `completed` — конечный статус;
- `cancelled` — конечный статус.

Разрешены только переходы:

```text
new        → processing
new        → cancelled
processing → completed
processing → cancelled
```

Попытка изменить конечный статус или выполнить недопустимый переход возвращает
`409 Conflict`.

## Валидация

При создании заказа проверяется:

- наличие хотя бы одной позиции;
- непустое название каждого товара (пробелы считаются пустым названием);
- `quantity > 0`;
- `price > 0`.

Нарушение любого правила возвращает `400 Bad Request`.

## Ошибки

Все ошибки API имеют единый JSON-формат:

```json
{
  "error": "status transition is not allowed",
  "code": "INVALID_STATUS_TRANSITION"
}
```

| Ситуация | HTTP-код | `code` |
|---|---:|---|
| Некорректный JSON или невалидные данные | 400 | `INVALID_REQUEST`, `INVALID_ORDER`, `INVALID_STATUS` |
| Некорректный идентификатор заказа | 400 | `INVALID_ORDER_ID` |
| Заказ не найден | 404 | `ORDER_NOT_FOUND` |
| Недопустимый переход статуса | 409 | `INVALID_STATUS_TRANSITION` |
| Внутренняя ошибка | 500 | `INTERNAL_ERROR` |

Для определения причины ошибки в коде используются `errors.Is` и предметные
ошибки пакета `internal/order`.

## Swagger

После запуска приложения Swagger UI доступен по адресу:

```text
http://localhost:8080/swagger/index.html
```

OpenAPI-спецификация:

```text
http://localhost:8080/swagger/doc.json
```

Документация сгенерирована через `swaggo/swag` и хранится в `docs/`. При изменении
аннотаций её нужно перегенерировать:

```bash
go install github.com/swaggo/swag/cmd/swag@v1.16.6
swag init -g cmd/api/main.go -o docs
```

## Логирование и middleware

Для каждого HTTP-запроса пишется структурированный JSON-лог с полями:

- `method`;
- `path`;
- `status`;
- `duration`;
- `request_id`.

`request_id` также возвращается клиенту в заголовке `X-Request-ID`. Если клиент
передал заголовок сам, он сохраняется.

Recovery middleware перехватывает панику, пишет её и стек в лог и возвращает
безопасный JSON-ответ:

```json
{"error":"internal server error","code":"INTERNAL_ERROR"}
```

## Тесты

```bash
go test ./...
go test ./internal/service/... -cover
```

Проверка покрытия:

```bash
go test ./internal/service/... -coverprofile=coverage.out
go tool cover -func=coverage.out
```

Покрытие пакета `internal/service` — 100%.

Тесты table-driven и используют подмену репозитория через интерфейс
`order.Repository`. Проверяются создание заказа, все правила валидации, расчёт
стоимости, получение заказа и списка, допустимые и недопустимые переходы,
конечные статусы, добавление записей в историю и её хронологический порядок.

## Проверки качества

```bash
gofmt -l .
go vet ./...
go build ./...
go test ./...
```

Или одной командой:

```bash
make check
```

## Структура проекта

```text
cmd/api/main.go                      точка входа, настройка зависимостей и Swagger
internal/handler/router.go           маршруты и health-check
internal/handler/order.go            HTTP-обработчики заказов
internal/handler/response.go         единый формат ошибок и JSON-ответов
internal/handler/middleware.go       логирование, request_id и recovery
internal/service/order_service.go    бизнес-логика
internal/service/order_service_test.go table-driven unit-тесты
internal/order/model.go              предметные типы и правила статусов
internal/order/errors.go             предметные ошибки
internal/order/repository.go         интерфейс хранилища
internal/repository/memory/          in-memory-репозиторий
docs/                                сгенерированная Swagger-документация
```

Зависимости передаются через конструкторы: `main` собирает репозиторий, сервис и
HTTP-роутер, а слой бизнес-логики зависит только от интерфейса
`order.Repository`.
