package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Polsky75/vyshmarket/internal/config"
	"github.com/Polsky75/vyshmarket/internal/gateway"
	"github.com/Polsky75/vyshmarket/internal/httpx"
)

func main() {
	addr := flag.String("addr", ":8080", "адрес HTTP")
	ordersURL := flag.String("orders-url", "http://127.0.0.1:8081", "адрес сервиса заказов")
	paymentsURL := flag.String("payments-url", "http://127.0.0.1:8082", "адрес сервиса оплат")
	flag.Parse()

	if err := config.Check(
		config.Addr(*addr),
		config.URL("orders-url", *ordersURL),
		config.URL("payments-url", *paymentsURL),
	); err != nil {
		fmt.Fprintf(os.Stderr, "конфигурация: %v\n", err)
		os.Exit(2)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	handler, err := gateway.NewHandler(*ordersURL, *paymentsURL)
	if err != nil {
		logger.Error("маршрутизация", "ошибка", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := httpx.Serve(ctx, *addr, handler, logger); err != nil {
		logger.Error("шлюз остановлен", "ошибка", err)
		os.Exit(1)
	}
}
