package payments_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Polsky75/vyshmarket/internal/payments"
)

func TestStoreErrors(t *testing.T) {
	store, _ := testStore(t)
	ctx := context.Background()
	user := fmt.Sprintf("test-store-%d", time.Now().UnixNano())

	if _, err := store.GetAccount(ctx, user); !errors.Is(err, payments.ErrAccountNotFound) {
		t.Fatalf("GetAccount: %v, ожидалась ErrAccountNotFound", err)
	}
	if _, err := store.TopUp(ctx, user, 100); !errors.Is(err, payments.ErrAccountNotFound) {
		t.Fatalf("TopUp: %v, ожидалась ErrAccountNotFound", err)
	}
	if _, err := store.CreateAccount(ctx, user); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if _, err := store.CreateAccount(ctx, user); !errors.Is(err, payments.ErrAccountExists) {
		t.Fatalf("CreateAccount повтор: %v, ожидалась ErrAccountExists", err)
	}
}
