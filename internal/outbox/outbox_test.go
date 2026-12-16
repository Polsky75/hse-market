package outbox_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/Polsky75/vyshmarket/internal/database"
	"github.com/Polsky75/vyshmarket/internal/orders"
	"github.com/Polsky75/vyshmarket/internal/outbox"
)

func newOutbox(t *testing.T) (*outbox.Store, *sql.DB) {
	t.Helper()

	dsn := os.Getenv("TEST_ORDERS_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_ORDERS_DATABASE_URL не задан")
	}

	ctx := context.Background()
	db, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("открыть базу: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	store := orders.NewPostgresStore(db)
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("схема: %v", err)
	}
	return outbox.New(db), db
}

func TestPendingOutboxAndMarkPublished(t *testing.T) {
	store, db := newOutbox(t)
	ctx := context.Background()

	var id int64
	err := db.QueryRowContext(
		ctx,
		`INSERT INTO outbox (topic, payload) VALUES ($1, $2) RETURNING id`,
		"test.outbox", []byte(`{}`),
	).Scan(&id)
	if err != nil {
		t.Fatalf("вставить запись: %v", err)
	}

	messages, err := store.PendingOutbox(ctx, 1000)
	if err != nil {
		t.Fatalf("PendingOutbox: %v", err)
	}

	found := false
	for _, message := range messages {
		if message.ID != id {
			continue
		}
		found = true
		if message.Topic != "test.outbox" {
			t.Errorf("тема = %q, ожидалась test.outbox", message.Topic)
		}
		if string(message.Payload) != "{}" {
			t.Errorf("payload = %q, ожидалось {}", message.Payload)
		}
	}
	if !found {
		t.Fatal("запись не найдена в outbox")
	}

	if err := store.MarkPublished(ctx, id); err != nil {
		t.Fatalf("MarkPublished: %v", err)
	}

	messages, err = store.PendingOutbox(ctx, 1000)
	if err != nil {
		t.Fatalf("PendingOutbox: %v", err)
	}
	for _, message := range messages {
		if message.ID == id {
			t.Fatal("опубликованная запись осталась в outbox")
		}
	}
}
