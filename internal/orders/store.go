package orders

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Polsky75/vyshmarket/internal/model"
)

//go:embed schema.sql
var schema string

var ErrNotFound = errors.New("заказ не найден")

type Store interface {
	Create(ctx context.Context, userID string, amount int64, description string) (model.Order, error)
	List(ctx context.Context, userID string) ([]model.Order, error)
	Get(ctx context.Context, id int64, userID string) (model.Order, error)
}

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) Migrate(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, schema)
	return err
}

func (s *PostgresStore) Create(ctx context.Context, userID string, amount int64, description string) (model.Order, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Order{}, fmt.Errorf("начать транзакцию: %w", err)
	}
	defer tx.Rollback()

	var order model.Order
	err = tx.QueryRowContext(
		ctx,
		`INSERT INTO orders (user_id, amount, description) VALUES ($1, $2, $3)
		 RETURNING id, user_id, amount, description, status, created_at`,
		userID, amount, description,
	).Scan(
		&order.ID, &order.UserID, &order.Amount, &order.Description,
		&order.Status, &order.CreatedAt,
	)
	if err != nil {
		return model.Order{}, fmt.Errorf("вставить заказ: %w", err)
	}

	payload, err := json.Marshal(model.PaymentRequested{
		OrderID: order.ID,
		UserID:  userID,
		Amount:  amount,
	})
	if err != nil {
		return model.Order{}, fmt.Errorf("собрать событие: %w", err)
	}
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO outbox (topic, payload) VALUES ($1, $2)`,
		model.TopicPaymentRequested, payload,
	); err != nil {
		return model.Order{}, fmt.Errorf("вставить событие в outbox: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return model.Order{}, fmt.Errorf("зафиксировать транзакцию: %w", err)
	}
	return order, nil
}

func (s *PostgresStore) List(ctx context.Context, userID string) ([]model.Order, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, user_id, amount, description, status, created_at
		 FROM orders WHERE user_id = $1 ORDER BY id`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("прочитать заказы: %w", err)
	}
	defer rows.Close()

	orders := make([]model.Order, 0)
	for rows.Next() {
		var order model.Order
		if err := rows.Scan(
			&order.ID, &order.UserID, &order.Amount, &order.Description,
			&order.Status, &order.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("разобрать заказ: %w", err)
		}
		orders = append(orders, order)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("прочитать заказы: %w", err)
	}
	return orders, nil
}

func (s *PostgresStore) Get(ctx context.Context, id int64, userID string) (model.Order, error) {
	var order model.Order
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, user_id, amount, description, status, created_at
		 FROM orders WHERE id = $1 AND user_id = $2`,
		id, userID,
	).Scan(
		&order.ID, &order.UserID, &order.Amount, &order.Description,
		&order.Status, &order.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Order{}, ErrNotFound
	}
	if err != nil {
		return model.Order{}, fmt.Errorf("прочитать заказ: %w", err)
	}
	return order, nil
}

func (s *PostgresStore) SetOrderStatus(ctx context.Context, id int64, status model.OrderStatus) error {
	_, err := s.db.ExecContext(
		ctx,
		`UPDATE orders SET status = $1 WHERE id = $2 AND status = 'NEW'`,
		status, id,
	)
	if err != nil {
		return fmt.Errorf("обновить статус: %w", err)
	}
	return nil
}
