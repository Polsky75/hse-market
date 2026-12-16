# API

Все запросы идут через шлюз `http://localhost:8080`. Пользователь передаёт
себя заголовком `X-User-ID` — он обязателен для всех операций, кроме
`/healthz`. Суммы — целые числа (`int64`), в одном и том же условном
номинале.

## Счета (Payments Service)

### POST /api/accounts

Создать счёт пользователя. Второй счёт тому же пользователю вернёт `409`.

```sh
curl -X POST -H "X-User-ID: ivanov" http://localhost:8080/api/accounts
```

Ответ `201`:

```json
{"user_id":"ivanov","balance":0,"created_at":"2026-12-16T14:00:00Z"}
```

### GET /api/accounts

Посмотреть баланс счёта.

```sh
curl -H "X-User-ID: ivanov" http://localhost:8080/api/accounts
```

Ответ `200` с объектом счёта; если счёта нет — `404`.

### POST /api/accounts/topup

Пополнить счёт на `amount`.

```sh
curl -X POST -H "X-User-ID: ivanov" -H "Content-Type: application/json" \
     -d '{"amount":1000}' http://localhost:8080/api/accounts/topup
```

Ответ `200` с новым балансом. Ошибки: `400` — сумма не положительная или
некорректный JSON, `404` — счёта нет.

## Заказы (Orders Service)

### POST /api/orders

Создать заказ. В одной транзакции с заказом пишется событие в `outbox`.

```sh
curl -X POST -H "X-User-ID: ivanov" -H "Content-Type: application/json" \
     -d '{"amount":300,"description":"книга"}' http://localhost:8080/api/orders
```

Ответ `201`:

```json
{
  "id":1,
  "user_id":"ivanov",
  "amount":300,
  "description":"книга",
  "status":"NEW",
  "created_at":"2026-12-16T14:00:00Z"
}
```

### GET /api/orders

Список заказов пользователя в порядке создания.

```sh
curl -H "X-User-ID: ivanov" http://localhost:8080/api/orders
```

Ответ `200`: `{"orders":[...]}`.

### GET /api/orders/{id}

Статус заказа. Чужой заказ выглядит как несуществующий — `404`.

```sh
curl -H "X-User-ID: ivanov" http://localhost:8080/api/orders/1
```

## Ошибки

| Код | Когда                                        | Тело              |
| --- | -------------------------------------------- | ----------------- |
| 400 | нет `X-User-ID`, некорректный JSON или сумма | `{"error":"..."}` |
| 404 | заказ или счёт не найден                     | `{"error":"..."}` |
| 409 | счёт уже создан                              | `{"error":"..."}` |
| 502 | сервис за шлюзом недоступен                  | `{"error":"..."}` |

## Внутренние API сервисов

Сервисы слушают `/orders`, `/accounts`, `/healthz` без префикса `/api`; шлюз
срезает `/api` при проксировании. Наружу порты сервисов не публикуются.

## События

Поток JetStream `MARKET` с темами:

| Событие      | Тема                       | Payload                                                                     |
| ------------ | -------------------------- | --------------------------------------------------------------------------- |
| Заказ создан | `orders.payment.requested` | `{"order_id":1,"user_id":"ivanov","amount":300}`                            |
| Итог оплаты  | `payments.payment.result`  | `{"order_id":1,"user_id":"ivanov","amount":300,"success":true,"reason":""}` |

Типы описаны в `internal/model`: `PaymentRequested` и `PaymentResult`.

Консьюмеры durable: `payments` подписан на `orders.payment.requested`,
`orders` — на `payments.payment.result`. Доставка at-least-once: сообщение
подтверждается после обработки, а дубликаты отсекает `inbox`. Ключ
дедупликации для `payments` — `payment:<order_id>`.
