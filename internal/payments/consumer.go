package payments

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"github.com/Polsky75/vyshmarket/internal/model"
)

func (s *PostgresStore) ProcessPayment(
	ctx context.Context,
	messageID string,
	event model.PaymentRequested,
) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("начать транзакцию: %w", err)
	}
	defer tx.Rollback()

	inserted, err := tx.ExecContext(
		ctx,
		`INSERT INTO inbox (message_id) VALUES ($1) ON CONFLICT (message_id) DO NOTHING`,
		messageID,
	)
	if err != nil {
		return false, fmt.Errorf("записать inbox: %w", err)
	}
	affected, err := inserted.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("inbox: %w", err)
	}
	if affected == 0 {
		return false, nil
	}

	success := false
	reason := ""

	var balance int64
	err = tx.QueryRowContext(
		ctx,
		`SELECT balance FROM accounts WHERE user_id = $1`,
		event.UserID,
	).Scan(&balance)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		reason = "account not found"
	case err != nil:
		return false, fmt.Errorf("прочитать счёт: %w", err)
	case balance < event.Amount:
		reason = "insufficient funds"
	default:
		debited, err := tx.ExecContext(
			ctx,
			`UPDATE accounts SET balance = balance - $1 WHERE user_id = $2 AND balance >= $1`,
			event.Amount, event.UserID,
		)
		if err != nil {
			return false, fmt.Errorf("списать средства: %w", err)
		}
		affected, err := debited.RowsAffected()
		if err != nil {
			return false, fmt.Errorf("списание: %w", err)
		}

		if affected == 0 {
			reason = "insufficient funds"
		} else {
			payment, err := tx.ExecContext(
				ctx,
				`INSERT INTO payments (order_id, user_id, amount) VALUES ($1, $2, $3)
				 ON CONFLICT (order_id) DO NOTHING`,
				event.OrderID, event.UserID, event.Amount,
			)
			if err != nil {
				return false, fmt.Errorf("записать платёж: %w", err)
			}
			affected, err := payment.RowsAffected()
			if err != nil {
				return false, fmt.Errorf("запись платежа: %w", err)
			}
			if affected == 0 {
				return false, nil
			}
			success = true
		}
	}

	payload, err := json.Marshal(model.PaymentResult{
		OrderID: event.OrderID,
		UserID:  event.UserID,
		Amount:  event.Amount,
		Success: success,
		Reason:  reason,
	})
	if err != nil {
		return false, fmt.Errorf("собрать результат: %w", err)
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO outbox (topic, payload) VALUES ($1, $2)`,
		model.TopicPaymentResult, payload,
	); err != nil {
		return false, fmt.Errorf("положить результат в outbox: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("зафиксировать транзакцию: %w", err)
	}
	return true, nil
}

func ConsumePayments(
	ctx context.Context,
	store *PostgresStore,
	consumer jetstream.Consumer,
	logger *slog.Logger,
) {
	_, err := consumer.Consume(func(message jetstream.Msg) {
		var event model.PaymentRequested
		if err := json.Unmarshal(message.Data(), &event); err != nil {
			logger.Error("разобрать заказ на оплату", "ошибка", err)
			_ = message.Term()
			return
		}

		messageID := fmt.Sprintf("payment:%d", event.OrderID)

		if _, err := store.ProcessPayment(ctx, messageID, event); err != nil {
			logger.Error("обработать оплату", "ошибка", err, "order_id", event.OrderID)
			_ = message.NakWithDelay(2 * time.Second)
			return
		}

		_ = message.Ack()
	})
	if err != nil {
		logger.Error("подписка на оплату", "ошибка", err)
	}
}
