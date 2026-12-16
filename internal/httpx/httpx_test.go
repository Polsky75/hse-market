package httpx_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Polsky75/vyshmarket/internal/httpx"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestWriteJSON(t *testing.T) {
	writer := httptest.NewRecorder()
	httpx.WriteJSON(writer, http.StatusCreated, map[string]string{"status": "ok"})

	if writer.Code != http.StatusCreated {
		t.Errorf("статус = %d, ожидался 201", writer.Code)
	}
	if contentType := writer.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Errorf("Content-Type = %q", contentType)
	}

	var body map[string]string
	if err := json.Unmarshal(writer.Body.Bytes(), &body); err != nil {
		t.Fatalf("разобрать тело: %v", err)
	}
	if body["status"] != "ok" {
		t.Errorf("тело = %v", body)
	}
}

func TestWriteError(t *testing.T) {
	writer := httptest.NewRecorder()
	httpx.WriteError(writer, http.StatusBadRequest, "плохой запрос")

	if writer.Code != http.StatusBadRequest {
		t.Errorf("статус = %d, ожидался 400", writer.Code)
	}

	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(writer.Body.Bytes(), &body); err != nil {
		t.Fatalf("разобрать тело: %v", err)
	}
	if body.Error != "плохой запрос" {
		t.Errorf("ошибка = %q", body.Error)
	}
}

func TestReadJSON(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}

	cases := []struct {
		name    string
		body    string
		limit   int64
		wantErr bool
	}{
		{"корректный", `{"name":"ok"}`, 1024, false},
		{"неизвестное поле", `{"name":"ok","extra":1}`, 1024, true},
		{"битый", `not json`, 1024, true},
		{"слишком большой", `{"name":"ok"}`, 5, true},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(test.body))
			var got payload
			err := httpx.ReadJSON(request, &got, test.limit)

			if test.wantErr {
				if err == nil {
					t.Fatal("ожидалась ошибка")
				}
				return
			}
			if err != nil {
				t.Fatalf("ReadJSON: %v", err)
			}
			if got.Name != "ok" {
				t.Errorf("name = %q, ожидалось ok", got.Name)
			}
		})
	}
}

func TestHealth(t *testing.T) {
	writer := httptest.NewRecorder()
	httpx.Health(writer, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if writer.Code != http.StatusOK {
		t.Errorf("статус = %d, ожидался 200", writer.Code)
	}
}

func TestServeStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- httpx.Serve(ctx, "127.0.0.1:0", http.NewServeMux(), testLogger())
	}()

	time.Sleep(100 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve вернул ошибку: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve не остановился")
	}
}

func TestServeListenError(t *testing.T) {
	err := httpx.Serve(context.Background(), "127.0.0.1:99999", http.NewServeMux(), testLogger())
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
}
