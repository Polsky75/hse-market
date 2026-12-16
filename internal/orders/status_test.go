package orders_test

import (
	"context"
	"os"
	"testing"

	"github.com/Polsky75/vyshmarket/internal/database"
	"github.com/Polsky75/vyshmarket/internal/model"
	"github.com/Polsky75/vyshmarket/internal/orders"
)

func testStore(t *testing.T) *orders.PostgresStore {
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
	return store
}

func TestSetOrderStatusIsIdempotent(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()

	order, err := store.Create(ctx, "test-status-user", 100, "статус")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := store.SetOrderStatus(ctx, order.ID, model.OrderFinished); err != nil {
		t.Fatalf("SetOrderStatus: %v", err)
	}
	if err := store.SetOrderStatus(ctx, order.ID, model.OrderCancelled); err != nil {
		t.Fatalf("SetOrderStatus: %v", err)
	}

	got, err := store.Get(ctx, order.ID, "test-status-user")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != model.OrderFinished {
		t.Fatalf("статус = %q, ожидался FINISHED", got.Status)
	}
}
