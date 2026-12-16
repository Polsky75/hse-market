package payments_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Polsky75/vyshmarket/internal/model"
	"github.com/Polsky75/vyshmarket/internal/payments"
)

type fakeStore struct {
	accounts map[string]model.Account
}

func newFakeStore() *fakeStore {
	return &fakeStore{accounts: make(map[string]model.Account)}
}

func (f *fakeStore) CreateAccount(ctx context.Context, userID string) (model.Account, error) {
	if _, exists := f.accounts[userID]; exists {
		return model.Account{}, payments.ErrAccountExists
	}
	account := model.Account{
		UserID:    userID,
		Balance:   0,
		CreatedAt: time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC),
	}
	f.accounts[userID] = account
	return account, nil
}

func (f *fakeStore) GetAccount(ctx context.Context, userID string) (model.Account, error) {
	account, exists := f.accounts[userID]
	if !exists {
		return model.Account{}, payments.ErrAccountNotFound
	}
	return account, nil
}

func (f *fakeStore) TopUp(ctx context.Context, userID string, amount int64) (model.Account, error) {
	account, exists := f.accounts[userID]
	if !exists {
		return model.Account{}, payments.ErrAccountNotFound
	}
	account.Balance += amount
	f.accounts[userID] = account
	return account, nil
}

func newServer(t *testing.T) (*httptest.Server, *fakeStore) {
	t.Helper()
	store := newFakeStore()
	server := httptest.NewServer(payments.NewServer(store).Handler())
	t.Cleanup(server.Close)
	return server, store
}

func do(t *testing.T, server *httptest.Server, method, path, user, body string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if user != "" {
		request.Header.Set("X-User-ID", user)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

func TestCreateAccount(t *testing.T) {
	server, _ := newServer(t)

	response := do(t, server, http.MethodPost, "/accounts", "u1", "")
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("статус = %d, ожидался 201", response.StatusCode)
	}

	duplicate := do(t, server, http.MethodPost, "/accounts", "u1", "")
	if duplicate.StatusCode != http.StatusConflict {
		t.Errorf("повторное создание: статус = %d, ожидался 409", duplicate.StatusCode)
	}

	noUser := do(t, server, http.MethodPost, "/accounts", "", "")
	if noUser.StatusCode != http.StatusBadRequest {
		t.Errorf("без заголовка: статус = %d, ожидался 400", noUser.StatusCode)
	}
}

func TestGetAccount(t *testing.T) {
	server, _ := newServer(t)

	missing := do(t, server, http.MethodGet, "/accounts", "u1", "")
	if missing.StatusCode != http.StatusNotFound {
		t.Errorf("нет счёта: статус = %d, ожидался 404", missing.StatusCode)
	}

	do(t, server, http.MethodPost, "/accounts", "u1", "")
	response := do(t, server, http.MethodGet, "/accounts", "u1", "")
	if response.StatusCode != http.StatusOK {
		t.Errorf("статус = %d, ожидался 200", response.StatusCode)
	}
}

func TestTopUp(t *testing.T) {
	server, _ := newServer(t)

	noAccount := do(t, server, http.MethodPost, "/accounts/topup", "u1", `{"amount":100}`)
	if noAccount.StatusCode != http.StatusNotFound {
		t.Errorf("нет счёта: статус = %d, ожидался 404", noAccount.StatusCode)
	}

	do(t, server, http.MethodPost, "/accounts", "u1", "")

	response := do(t, server, http.MethodPost, "/accounts/topup", "u1", `{"amount":100}`)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("статус = %d, ожидался 200", response.StatusCode)
	}

	bad := do(t, server, http.MethodPost, "/accounts/topup", "u1", `{"amount":-1}`)
	if bad.StatusCode != http.StatusBadRequest {
		t.Errorf("отрицательная сумма: статус = %d, ожидался 400", bad.StatusCode)
	}

	badJSON := do(t, server, http.MethodPost, "/accounts/topup", "u1", `not json`)
	if badJSON.StatusCode != http.StatusBadRequest {
		t.Errorf("битый JSON: статус = %d, ожидался 400", badJSON.StatusCode)
	}
}

type failingStore struct{}

func (failingStore) CreateAccount(ctx context.Context, userID string) (model.Account, error) {
	return model.Account{}, errors.New("boom")
}

func (failingStore) GetAccount(ctx context.Context, userID string) (model.Account, error) {
	return model.Account{}, errors.New("boom")
}

func (failingStore) TopUp(ctx context.Context, userID string, amount int64) (model.Account, error) {
	return model.Account{}, errors.New("boom")
}

func TestServerStoreErrors(t *testing.T) {
	server := httptest.NewServer(payments.NewServer(failingStore{}).Handler())
	t.Cleanup(server.Close)

	cases := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/accounts", ""},
		{http.MethodGet, "/accounts", ""},
		{http.MethodPost, "/accounts/topup", `{"amount":10}`},
	}

	for _, test := range cases {
		response := do(t, server, test.method, test.path, "u1", test.body)
		if response.StatusCode != http.StatusInternalServerError {
			t.Errorf("%s %s: статус = %d, ожидался 500", test.method, test.path, response.StatusCode)
		}
	}
}
