package config_test

import (
	"errors"
	"testing"

	"github.com/Polsky75/vyshmarket/internal/config"
)

func TestAddr(t *testing.T) {
	cases := map[string]bool{
		":8080":           true,
		"127.0.0.1:8080":  true,
		"":                false,
		"8080":            false,
		"localhost":       false,
		"127.0.0.1:abc":   false,
		"127.0.0.1:70000": false,
	}
	for value, wantOK := range cases {
		err := config.Addr(value)
		if wantOK && err != nil {
			t.Errorf("Addr(%q) = %v, ожидался успех", value, err)
		}
		if !wantOK && err == nil {
			t.Errorf("Addr(%q) прошёл, ожидалась ошибка", value)
		}
	}
}

func TestURL(t *testing.T) {
	cases := map[string]bool{
		"http://orders:8081": true,
		"https://payments":   true,
		"orders:8081":        false,
		"ftp://orders":       false,
		"http://":            false,
	}
	for value, wantOK := range cases {
		err := config.URL("orders-url", value)
		if wantOK && err != nil {
			t.Errorf("URL(%q) = %v, ожидался успех", value, err)
		}
		if !wantOK && err == nil {
			t.Errorf("URL(%q) прошёл, ожидалась ошибка", value)
		}
	}
}

func TestDatabaseURL(t *testing.T) {
	cases := map[string]bool{
		"postgres://postgres:postgres@postgres:5432/orders?sslmode=disable": true,
		"postgresql://user@localhost/db":                                    true,
		"postgres://postgres@postgres:5432/":                                false,
		"http://postgres:5432/orders":                                       false,
		"postgres://":                                                       false,
	}
	for value, wantOK := range cases {
		err := config.DatabaseURL("database-url", value)
		if wantOK && err != nil {
			t.Errorf("DatabaseURL(%q) = %v, ожидался успех", value, err)
		}
		if !wantOK && err == nil {
			t.Errorf("DatabaseURL(%q) прошёл, ожидалась ошибка", value)
		}
	}
}

func TestNATSURL(t *testing.T) {
	cases := map[string]bool{
		"nats://nats:4222":      true,
		"nats://127.0.0.1:4222": true,
		"tls://nats:4222":       true,
		"http://nats:4222":      false,
		"nats://":               false,
		"nats":                  false,
	}
	for value, wantOK := range cases {
		err := config.NATSURL("nats-url", value)
		if wantOK && err != nil {
			t.Errorf("NATSURL(%q) = %v, ожидался успех", value, err)
		}
		if !wantOK && err == nil {
			t.Errorf("NATSURL(%q) прошёл, ожидалась ошибка", value)
		}
	}
}

func TestCheck(t *testing.T) {
	if err := config.Check(nil, nil); err != nil {
		t.Fatalf("Check(nil, nil) = %v", err)
	}

	first := errors.New("первая")
	second := errors.New("вторая")
	if err := config.Check(first, second); !errors.Is(err, first) {
		t.Fatalf("Check вернул %v, ожидалась первая ошибка", err)
	}
}
