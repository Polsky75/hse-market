package gateway_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Polsky75/vyshmarket/internal/gateway"
)

func echoServer(t *testing.T, name string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"service": name,
			"path":    r.URL.Path,
			"user":    r.Header.Get("X-User-ID"),
		})
	}))
	t.Cleanup(server.Close)
	return server
}

func TestRouting(t *testing.T) {
	orders := echoServer(t, "orders")
	payments := echoServer(t, "payments")

	handler, err := gateway.NewHandler(orders.URL, payments.URL)
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	cases := []struct {
		path    string
		service string
		target  string
	}{
		{"/api/orders", "orders", "/orders"},
		{"/api/orders/42", "orders", "/orders/42"},
		{"/api/accounts", "payments", "/accounts"},
		{"/api/accounts/topup", "payments", "/accounts/topup"},
	}

	for _, test := range cases {
		request, err := http.NewRequest(http.MethodGet, server.URL+test.path, nil)
		if err != nil {
			t.Fatalf("NewRequest: %v", err)
		}
		request.Header.Set("X-User-ID", "u1")

		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatalf("Do: %v", err)
		}

		var payload map[string]string
		if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
			response.Body.Close()
			t.Fatalf("разобрать ответ: %v", err)
		}
		response.Body.Close()

		if payload["service"] != test.service {
			t.Errorf("%s: сервис = %q, ожидался %q", test.path, payload["service"], test.service)
		}
		if payload["path"] != test.target {
			t.Errorf("%s: путь = %q, ожидался %q", test.path, payload["path"], test.target)
		}
		if payload["user"] != "u1" {
			t.Errorf("%s: пользователь = %q, ожидался u1", test.path, payload["user"])
		}
	}
}

func TestHealth(t *testing.T) {
	handler, err := gateway.NewHandler("http://127.0.0.1:1", "http://127.0.0.1:2")
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	response, err := http.Get(server.URL + "/healthz")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Errorf("статус = %d, ожидался 200", response.StatusCode)
	}
}

func TestBackendDown(t *testing.T) {
	handler, err := gateway.NewHandler("http://127.0.0.1:1", "http://127.0.0.1:2")
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	response, err := http.Get(server.URL + "/api/orders")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer response.Body.Close()

	var payload struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatalf("разобрать ответ: %v", err)
	}
	if response.StatusCode != http.StatusBadGateway || payload.Error == "" {
		t.Errorf("статус = %d, тело = %+v", response.StatusCode, payload)
	}
}

func TestInvalidURL(t *testing.T) {
	cases := [][2]string{
		{"://bad", "http://127.0.0.1:2"},
		{"http://127.0.0.1:1", "://bad"},
	}
	for _, urls := range cases {
		if _, err := gateway.NewHandler(urls[0], urls[1]); err == nil {
			t.Errorf("NewHandler(%q, %q) прошёл, ожидалась ошибка", urls[0], urls[1])
		}
	}
}
