package payments_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Polsky75/vyshmarket/internal/database"
	"github.com/Polsky75/vyshmarket/internal/model"
	"github.com/Polsky75/vyshmarket/internal/payments"
)

func testStore(t *testing.T) (*payments.PostgresStore, *sql.DB) {
	t.Helper()

	dsn := os.Getenv("TEST_PAYMENTS_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_PAYMENTS_DATABASE_URL не задан")
	}

	ctx := context.Background()
	db, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("открыть базу: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	store := payments.NewPostgresStore(db)
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("схема: %v", err)
	}
	return store, db
}

func TestProcessPaymentSuccessAndDuplicate(t *testing.T) {
	store, db := testStore(t)
	ctx := context.Background()

	user := fmt.Sprintf("test-success-%d", time.Now().UnixNano())
	order := time.Now().UnixNano()

	if _, err := store.CreateAccount(ctx, user); err != nil {
		t.Fatalf("создать счёт: %v", err)
	}
	if _, err := store.TopUp(ctx, user, 1000); err != nil {
		t.Fatalf("пополнить: %v", err)
	}

	event := model.PaymentRequested{OrderID: order, UserID: user, Amount: 300}
	messageID := fmt.Sprintf("payment:%d", order)

	processed, err := store.ProcessPayment(ctx, messageID, event)
	if err != nil || !processed {
		t.Fatalf("ProcessPayment: processed=%v err=%v", processed, err)
	}

	account, err := store.GetAccount(ctx, user)
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	if account.Balance != 700 {
		t.Fatalf("баланс = %d, ожидалось 700", account.Balance)
	}

	processed, err = store.ProcessPayment(ctx, messageID, event)
	if err != nil || processed {
		t.Fatalf("повтор: processed=%v err=%v", processed, err)
	}

	account, err = store.GetAccount(ctx, user)
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	if account.Balance != 700 {
		t.Fatalf("после повтора баланс = %d, ожидалось 700", account.Balance)
	}

	var count int
	if err := db.QueryRowContext(
		ctx,
		`SELECT count(*) FROM payments WHERE order_id = $1`,
		order,
	).Scan(&count); err != nil {
		t.Fatalf("посчитать платежи: %v", err)
	}
	if count != 1 {
		t.Fatalf("платежей = %d, ожидался 1", count)
	}
}

func TestProcessPaymentAccountNotFound(t *testing.T) {
	store, db := testStore(t)
	ctx := context.Background()

	order := time.Now().UnixNano()
	event := model.PaymentRequested{
		OrderID: order,
		UserID:  fmt.Sprintf("test-missing-%d", order),
		Amount:  100,
	}

	processed, err := store.ProcessPayment(ctx, fmt.Sprintf("payment:%d", order), event)
	if err != nil || !processed {
		t.Fatalf("ProcessPayment: processed=%v err=%v", processed, err)
	}

	var reason string
	if err := db.QueryRowContext(
		ctx,
		`SELECT payload->>'reason' FROM outbox
		 WHERE topic = $1 AND (payload->>'order_id')::bigint = $2
		 ORDER BY id DESC LIMIT 1`,
		model.TopicPaymentResult, order,
	).Scan(&reason); err != nil {
		t.Fatalf("прочитать outbox: %v", err)
	}
	if reason != "account not found" {
		t.Fatalf("причина = %q, ожидалось account not found", reason)
	}
}

func TestProcessPaymentInsufficientFunds(t *testing.T) {
	store, db := testStore(t)
	ctx := context.Background()

	user := fmt.Sprintf("test-poor-%d", time.Now().UnixNano())
	order := time.Now().UnixNano()

	if _, err := store.CreateAccount(ctx, user); err != nil {
		t.Fatalf("создать счёт: %v", err)
	}
	if _, err := store.TopUp(ctx, user, 100); err != nil {
		t.Fatalf("пополнить: %v", err)
	}

	event := model.PaymentRequested{OrderID: order, UserID: user, Amount: 300}
	if _, err := store.ProcessPayment(ctx, fmt.Sprintf("payment:%d", order), event); err != nil {
		t.Fatalf("ProcessPayment: %v", err)
	}

	account, err := store.GetAccount(ctx, user)
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	if account.Balance != 100 {
		t.Fatalf("баланс = %d, ожидалось 100", account.Balance)
	}

	var reason string
	if err := db.QueryRowContext(
		ctx,
		`SELECT payload->>'reason' FROM outbox
		 WHERE topic = $1 AND (payload->>'order_id')::bigint = $2
		 ORDER BY id DESC LIMIT 1`,
		model.TopicPaymentResult, order,
	).Scan(&reason); err != nil {
		t.Fatalf("прочитать outbox: %v", err)
	}
	if reason != "insufficient funds" {
		t.Fatalf("причина = %q, ожидалось insufficient funds", reason)
	}
}
