package orders

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"github.com/Polsky75/vyshmarket/internal/model"
)

func ConsumeResults(
	ctx context.Context,
	store *PostgresStore,
	consumer jetstream.Consumer,
	logger *slog.Logger,
) {
	_, err := consumer.Consume(func(message jetstream.Msg) {
		var result model.PaymentResult
		if err := json.Unmarshal(message.Data(), &result); err != nil {
			logger.Error("разобрать результат оплаты", "ошибка", err)
			_ = message.Term()
			return
		}

		status := model.OrderCancelled
		if result.Success {
			status = model.OrderFinished
		}

		if err := store.SetOrderStatus(ctx, result.OrderID, status); err != nil {
			logger.Error("обновить статус заказа", "ошибка", err, "order_id", result.OrderID)
			_ = message.NakWithDelay(2 * time.Second)
			return
		}

		_ = message.Ack()
	})
	if err != nil {
		logger.Error("подписка на результаты оплаты", "ошибка", err)
	}
}
