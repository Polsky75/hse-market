# ВышМаркет

Микросервисный маркетплейс: пользователь создаёт счёт, пополняет его и
оформляет заказы. Создание заказа асинхронно запускает оплату; результат
оплаты меняет статус заказа.

## Сервисы

| Сервис | Ответственность | Порт |
|---|---|---|
| `gateway` | только маршрутизация запросов | 8080 |
| `orders` | создание, список и статус заказов | 8081 |
| `payments` | счета, пополнение и баланс | 8082 |

Есть два хранилища: у `orders` своя база, у `payments` своя. Для асинхронного
обмена в стеке предусмотрен NATS JetStream.

## Требования

- Go 1.25 или новее — для локального запуска.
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

## Текущее состояние

Готовы синхронные части: счета, пополнение, баланс, создание заказа с записью
события в `outbox`, список и статус заказов. Асинхронная обработка оплаты
(Transactional Outbox/Inbox, брокер) пока не реализована — после создания
заказ остаётся в статусе `NEW`. План и критерии — в
[docs/next-steps.md](docs/next-steps.md).

## Документация

- [Архитектура](docs/architecture.md)
- [API](docs/api.md)
- [Что осталось сделать](docs/next-steps.md)
- [Решение об архитектуре](docs/decisions/001-architecture.md)
