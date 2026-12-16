package orders_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Polsky75/vyshmarket/internal/model"
	"github.com/Polsky75/vyshmarket/internal/orders"
)

type fakeStore struct {
	orders []model.Order
}

func (f *fakeStore) Create(ctx context.Context, userID string, amount int64, description string) (model.Order, error) {
	order := model.Order{
		ID:          int64(len(f.orders) + 1),
		UserID:      userID,
		Amount:      amount,
		Description: description,
		Status:      model.OrderNew,
		CreatedAt:   time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC),
	}
	f.orders = append(f.orders, order)
	return order, nil
}

func (f *fakeStore) List(ctx context.Context, userID string) ([]model.Order, error) {
	result := make([]model.Order, 0)
	for _, order := range f.orders {
		if order.UserID == userID {
			result = append(result, order)
		}
	}
	return result, nil
}

func (f *fakeStore) Get(ctx context.Context, id int64, userID string) (model.Order, error) {
	for _, order := range f.orders {
		if order.ID == id && order.UserID == userID {
			return order, nil
		}
	}
	return model.Order{}, orders.ErrNotFound
}

func newServer(t *testing.T) (*httptest.Server, *fakeStore) {
	t.Helper()
	store := &fakeStore{}
	server := httptest.NewServer(orders.NewServer(store).Handler())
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

func TestCreateRequiresUser(t *testing.T) {
	server, _ := newServer(t)

	response := do(t, server, http.MethodPost, "/orders", "", `{"amount":100}`)
	if response.StatusCode != http.StatusBadRequest {
		t.Errorf("статус = %d, ожидался 400", response.StatusCode)
	}
}

func TestCreateOrder(t *testing.T) {
	server, _ := newServer(t)

	response := do(t, server, http.MethodPost, "/orders", "u1", `{"amount":100,"description":"подарок"}`)
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("статус = %d, ожидался 201", response.StatusCode)
	}

	var order model.Order
	if err := json.NewDecoder(response.Body).Decode(&order); err != nil {
		t.Fatalf("разобрать ответ: %v", err)
	}
	if order.UserID != "u1" || order.Amount != 100 || order.Description != "подарок" {
		t.Errorf("заказ = %+v", order)
	}
	if order.Status != model.OrderNew {
		t.Errorf("статус = %q, ожидался NEW", order.Status)
	}
}

func TestCreateRejectsBadAmount(t *testing.T) {
	server, _ := newServer(t)

	for _, body := range []string{`{"amount":0}`, `{"amount":-5}`, `{"amount":10,"extra":1}`, `not json`} {
		response := do(t, server, http.MethodPost, "/orders", "u1", body)
		if response.StatusCode != http.StatusBadRequest {
			t.Errorf("body %q: статус %d, ожидался 400", body, response.StatusCode)
		}
	}
}

func TestListReturnsEmptyArray(t *testing.T) {
	server, _ := newServer(t)

	response := do(t, server, http.MethodGet, "/orders", "u1", "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("статус = %d", response.StatusCode)
	}

	var payload map[string]json.RawMessage
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatalf("разобрать ответ: %v", err)
	}
	if string(payload["orders"]) != "[]" {
		t.Errorf("orders = %s, ожидался пустой массив", payload["orders"])
	}
}

func TestGetOrder(t *testing.T) {
	server, _ := newServer(t)

	do(t, server, http.MethodPost, "/orders", "u1", `{"amount":100}`)

	response := do(t, server, http.MethodGet, "/orders/1", "u1", "")
	if response.StatusCode != http.StatusOK {
		t.Errorf("статус = %d, ожидался 200", response.StatusCode)
	}

	other := do(t, server, http.MethodGet, "/orders/1", "u2", "")
	if other.StatusCode != http.StatusNotFound {
		t.Errorf("чужой заказ: статус = %d, ожидался 404", other.StatusCode)
	}

	bad := do(t, server, http.MethodGet, "/orders/abc", "u1", "")
	if bad.StatusCode != http.StatusBadRequest {
		t.Errorf("нечисловой номер: статус = %d, ожидался 400", bad.StatusCode)
	}
}

func TestStoreError(t *testing.T) {
	store := &failingStore{}
	server := httptest.NewServer(orders.NewServer(store).Handler())
	t.Cleanup(server.Close)

	response := do(t, server, http.MethodPost, "/orders", "u1", `{"amount":10}`)
	if response.StatusCode != http.StatusInternalServerError {
		t.Errorf("статус = %d, ожидался 500", response.StatusCode)
	}
}

type failingStore struct{}

func (failingStore) Create(ctx context.Context, userID string, amount int64, description string) (model.Order, error) {
	return model.Order{}, errors.New("boom")
}

func (failingStore) List(ctx context.Context, userID string) ([]model.Order, error) {
	return nil, fmt.Errorf("boom")
}

func (failingStore) Get(ctx context.Context, id int64, userID string) (model.Order, error) {
	return model.Order{}, errors.New("boom")
}

func TestListStoreError(t *testing.T) {
	server := httptest.NewServer(orders.NewServer(&failingStore{}).Handler())
	t.Cleanup(server.Close)

	response := do(t, server, http.MethodGet, "/orders", "u1", "")
	if response.StatusCode != http.StatusInternalServerError {
		t.Errorf("статус = %d, ожидался 500", response.StatusCode)
	}
}

func TestGetStoreError(t *testing.T) {
	server := httptest.NewServer(orders.NewServer(&failingStore{}).Handler())
	t.Cleanup(server.Close)

	response := do(t, server, http.MethodGet, "/orders/1", "u1", "")
	if response.StatusCode != http.StatusInternalServerError {
		t.Errorf("статус = %d, ожидался 500", response.StatusCode)
	}
}

func TestListWithOrders(t *testing.T) {
	server, _ := newServer(t)

	do(t, server, http.MethodPost, "/orders", "u1", `{"amount":10}`)
	do(t, server, http.MethodPost, "/orders", "u1", `{"amount":20}`)

	response := do(t, server, http.MethodGet, "/orders", "u1", "")
	var payload struct {
		Orders []model.Order `json:"orders"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatalf("разобрать ответ: %v", err)
	}
	if len(payload.Orders) != 2 {
		t.Fatalf("заказов = %d, ожидалось 2", len(payload.Orders))
	}
	for _, order := range payload.Orders {
		if order.UserID != "u1" || order.Status != model.OrderNew {
			t.Errorf("заказ = %+v", order)
		}
	}
}
