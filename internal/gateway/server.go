package gateway

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"

	"github.com/Polsky75/vyshmarket/internal/httpx"
)

func NewHandler(ordersURL, paymentsURL string) (http.Handler, error) {
	ordersProxy, err := newProxy(ordersURL)
	if err != nil {
		return nil, fmt.Errorf("сервис заказов: %w", err)
	}
	paymentsProxy, err := newProxy(paymentsURL)
	if err != nil {
		return nil, fmt.Errorf("сервис оплат: %w", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/api/orders", http.StripPrefix("/api", ordersProxy))
	mux.Handle("/api/orders/", http.StripPrefix("/api", ordersProxy))
	mux.Handle("/api/accounts", http.StripPrefix("/api", paymentsProxy))
	mux.Handle("/api/accounts/", http.StripPrefix("/api", paymentsProxy))
	mux.HandleFunc("GET /healthz", httpx.Health)
	return mux, nil
}

func newProxy(target string) (*httputil.ReverseProxy, error) {
	parsed, err := url.Parse(target)
	if err != nil {
		return nil, fmt.Errorf("адрес %q: %w", target, err)
	}

	proxy := httputil.NewSingleHostReverseProxy(parsed)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		httpx.WriteError(w, http.StatusBadGateway, "сервис недоступен")
	}
	return proxy, nil
}
