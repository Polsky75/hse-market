package broker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/Polsky75/vyshmarket/internal/model"
)

const streamName = "MARKET"

type Client struct {
	conn *nats.Conn
	JS   jetstream.JetStream
}

func Connect(ctx context.Context, url string) (*Client, error) {
	conn, err := nats.Connect(url)
	if err != nil {
		return nil, fmt.Errorf("подключиться к NATS: %w", err)
	}

	js, err := jetstream.New(conn)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("создать JetStream: %w", err)
	}

	if _, err := js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:       streamName,
		Subjects:   []string{model.TopicPaymentRequested, model.TopicPaymentResult},
		Storage:    jetstream.FileStorage,
		Duplicates: 2 * time.Minute,
	}); err != nil {
		conn.Close()
		return nil, fmt.Errorf("создать поток: %w", err)
	}

	return &Client{conn: conn, JS: js}, nil
}

func (c *Client) Close() {
	_ = c.conn.Drain()
}

func (c *Client) EnsureConsumer(ctx context.Context, durable, subject string) (jetstream.Consumer, error) {
	return c.JS.CreateOrUpdateConsumer(ctx, streamName, jetstream.ConsumerConfig{
		Durable:       durable,
		FilterSubject: subject,
		AckPolicy:     jetstream.AckExplicitPolicy,
		AckWait:       30 * time.Second,
	})
}

type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte, opts ...jetstream.PublishOpt) (*jetstream.PubAck, error)
}

type OutboxStore interface {
	PendingOutbox(ctx context.Context, limit int) ([]model.OutboxMessage, error)
	MarkPublished(ctx context.Context, id int64) error
}

func Relay(ctx context.Context, store OutboxStore, publisher Publisher, prefix string, logger *slog.Logger) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		relayBatch(ctx, store, publisher, prefix, logger)

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func relayBatch(ctx context.Context, store OutboxStore, publisher Publisher, prefix string, logger *slog.Logger) {
	for {
		messages, err := store.PendingOutbox(ctx, 100)
		if err != nil {
			logger.Error("прочитать outbox", "ошибка", err)
			return
		}
		if len(messages) == 0 {
			return
		}

		for _, message := range messages {
			if _, err := publisher.Publish(
				ctx,
				message.Topic,
				message.Payload,
				jetstream.WithMsgID(fmt.Sprintf("%s-outbox-%d", prefix, message.ID)),
			); err != nil {
				logger.Error("опубликовать событие", "ошибка", err, "id", message.ID)
				return
			}

			if err := store.MarkPublished(ctx, message.ID); err != nil {
				logger.Error("отметить событие", "ошибка", err, "id", message.ID)
				return
			}

			logger.Info("событие опубликовано", "id", message.ID, "тема", message.Topic)
		}
	}
}
