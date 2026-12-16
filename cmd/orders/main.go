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
	"github.com/Polsky75/vyshmarket/internal/database"
	"github.com/Polsky75/vyshmarket/internal/httpx"
	"github.com/Polsky75/vyshmarket/internal/orders"
)

func main() {
	addr := flag.String("addr", ":8081", "адрес HTTP")
	databaseURL := flag.String("database-url", "postgres://postgres:postgres@127.0.0.1:5432/orders?sslmode=disable", "адрес базы заказов")
	flag.Parse()

	if err := config.Check(
		config.Addr(*addr),
		config.DatabaseURL("database-url", *databaseURL),
	); err != nil {
		fmt.Fprintf(os.Stderr, "конфигурация: %v\n", err)
		os.Exit(2)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(ctx, *databaseURL)
	if err != nil {
		logger.Error("база заказов", "ошибка", err)
		os.Exit(1)
	}
	defer db.Close()

	store := orders.NewPostgresStore(db)
	if err := store.Migrate(ctx); err != nil {
		logger.Error("схема заказов", "ошибка", err)
		os.Exit(1)
	}

	handler := orders.NewServer(store).Handler()
	if err := httpx.Serve(ctx, *addr, handler, logger); err != nil {
		logger.Error("сервис заказов остановлен", "ошибка", err)
		os.Exit(1)
	}
}
