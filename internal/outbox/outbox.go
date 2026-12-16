package outbox

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/Polsky75/vyshmarket/internal/model"
)

type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) PendingOutbox(ctx context.Context, limit int) ([]model.OutboxMessage, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, topic, payload::text
		 FROM outbox WHERE published_at IS NULL ORDER BY id LIMIT $1`,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("прочитать outbox: %w", err)
	}
	defer rows.Close()

	messages := make([]model.OutboxMessage, 0)
	for rows.Next() {
		var message model.OutboxMessage
		var payload string
		if err := rows.Scan(&message.ID, &message.Topic, &payload); err != nil {
			return nil, fmt.Errorf("разобрать outbox: %w", err)
		}
		message.Payload = []byte(payload)
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("прочитать outbox: %w", err)
	}
	return messages, nil
}

func (s *Store) MarkPublished(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(
		ctx,
		`UPDATE outbox SET published_at = now() WHERE id = $1`,
		id,
	)
	if err != nil {
		return fmt.Errorf("отметить публикацию: %w", err)
	}
	return nil
}
