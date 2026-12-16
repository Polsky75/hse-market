# ВышМаркет

Микросервисный маркетплейс: пользователь создаёт счёт, пополняет его и
оформляет заказы. Создание заказа асинхронно запускает оплату; результат
оплаты меняет статус заказа.

## Сервисы

| Сервис     | Ответственность                   | Порт |
| ---------- | --------------------------------- | ---- |
| `gateway`  | только маршрутизация запросов     | 8080 |
| `orders`   | создание, список и статус заказов | 8081 |
| `payments` | счета, пополнение и баланс        | 8082 |

Есть два хранилища: у `orders` своя база, у `payments` своя. Для асинхронного
обмена в стеке предусмотрен NATS JetStream.

## Требования

- Go 1.26 или новее — для локального запуска.
- Docker и Docker Compose — для запуска в контейнерах.

## Запуск

```sh
docker compose up --build
```

Шлюз начинает слушать http://localhost:8080, когда `orders` и `payments`
становятся готовы. После остановки данные сохраняются в томе `postgres-data`.

Пример сценария:

```sh
# создать счёт
curl -X POST -H "X-User-ID: ivanov" http://localhost:8080/api/accounts

# пополнить
curl -X POST -H "X-User-ID: ivanov" -H "Content-Type: application/json" \
     -d '{"amount":1000}' http://localhost:8080/api/accounts/topup

# посмотреть баланс
curl -H "X-User-ID: ivanov" http://localhost:8080/api/accounts

# создать заказ
curl -X POST -H "X-User-ID: ivanov" -H "Content-Type: application/json" \
     -d '{"amount":300,"description":"книга"}' http://localhost:8080/api/orders

# список заказов и статус одного
curl -H "X-User-ID: ivanov" http://localhost:8080/api/orders
curl -H "X-User-ID: ivanov" http://localhost:8080/api/orders/1
```

Покупатель передаёт себя заголовком `X-User-ID`; шлюз передаёт его сервисам
без изменений.

## Как оплачивается заказ

1. `POST /api/orders` создаёт заказ `NEW` и событие `orders.payment.requested`
   в `outbox` — одной транзакцией.
2. Relay `orders` публикует неотправленные записи `outbox` в NATS JetStream и
   ставит `published_at`.
3. `payments` получает сообщение, пишет `message_id` в `inbox`, проверяет
   счёт и атомарно списывает сумму, затем кладёт результат в свой `outbox`.
4. Relay `payments` публикует `payments.payment.result`.
5. `orders` обновляет статус заказа: `FINISHED` или `CANCELLED`.

## Паттерны отказоустойчивости

- **Transactional Outbox** в `orders` и `payments`: событие и изменение данных
  фиксируются одной транзакцией. После падения или рестарта запись остаётся в
  базе и будет опубликована.
- **Transactional Inbox** в `payments`: уникальный `message_id`
  (`payment:<order_id>`) отсекает повторную обработку.
- **At-least-once**: NATS JetStream доставляет сообщение, пока оно не
  подтверждено, поэтому дубликаты возможны. Ошибка брокера не теряет событие —
  оно остаётся в `outbox` с пустым `published_at`.
- **Effectively exactly-once**: дубликат не списывает деньги второй раз —
  `inbox`, уникальный `order_id` в `payments` и одна транзакция на обработку.
  Брокер сам exactly-once не гарантирует.
- **Параллельные операции**: баланс меняется условным
  `UPDATE ... WHERE balance >= $1` (CAS), поэтому два списания не уведут счёт
  в минус.
- **Идемпотентный статус**: `UPDATE ... WHERE status = 'NEW'` — повторное
  событие не меняет финальный статус.
- **Рестарт**: заказы, счета, `inbox` и `outbox` хранятся в PostgreSQL. После
  перезапуска сервисы продолжают с того же места.

## Документация

- [Архитектура](docs/architecture.md)
- [API](docs/api.md)
- [Что осталось сделать](docs/next-steps.md)
- [Решение об архитектуре](docs/decisions/001-architecture.md)
