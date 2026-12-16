package orders

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"github.com/Polsky75/vyshmarket/internal/model"
)

type StatusSetter interface {
	SetOrderStatus(ctx context.Context, id int64, status model.OrderStatus) error
}

func HandleResult(ctx context.Context, store StatusSetter, data []byte) (bool, error) {
	var result model.PaymentResult
	if err := json.Unmarshal(data, &result); err != nil {
		return false, fmt.Errorf("разобрать результат оплаты: %w", err)
	}

	status := model.OrderCancelled
	if result.Success {
		status = model.OrderFinished
	}

	if err := store.SetOrderStatus(ctx, result.OrderID, status); err != nil {
		return true, err
	}
	return true, nil
}

func ConsumeResults(
	ctx context.Context,
	store StatusSetter,
	consumer jetstream.Consumer,
	logger *slog.Logger,
) {
	_, err := consumer.Consume(func(message jetstream.Msg) {
		parsed, err := HandleResult(ctx, store, message.Data())
		if err != nil {
			logger.Error("обработать результат оплаты", "ошибка", err)
			if parsed {
				_ = message.NakWithDelay(2 * time.Second)
			} else {
				_ = message.Term()
			}
			return
		}

		_ = message.Ack()
	})
	if err != nil {
		logger.Error("подписка на результаты оплаты", "ошибка", err)
	}
}
