package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Polsky75/vyshmarket/internal/broker"
	"github.com/Polsky75/vyshmarket/internal/config"
	"github.com/Polsky75/vyshmarket/internal/database"
	"github.com/Polsky75/vyshmarket/internal/httpx"
	"github.com/Polsky75/vyshmarket/internal/model"
	"github.com/Polsky75/vyshmarket/internal/outbox"
	"github.com/Polsky75/vyshmarket/internal/payments"
)

func main() {
	addr := flag.String("addr", ":8082", "адрес HTTP")
	databaseURL := flag.String("database-url", "postgres://postgres:postgres@127.0.0.1:5432/payments?sslmode=disable", "адрес базы оплат")
	natsURL := flag.String("nats-url", "nats://127.0.0.1:4222", "адрес NATS")
	flag.Parse()

	if err := config.Check(
		config.Addr(*addr),
		config.DatabaseURL("database-url", *databaseURL),
		config.NATSURL("nats-url", *natsURL),
	); err != nil {
		fmt.Fprintf(os.Stderr, "конфигурация: %v\n", err)
		os.Exit(2)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(ctx, *databaseURL)
	if err != nil {
		logger.Error("база оплат", "ошибка", err)
		os.Exit(1)
	}
	defer db.Close()

	store := payments.NewPostgresStore(db)
	if err := store.Migrate(ctx); err != nil {
		logger.Error("схема оплат", "ошибка", err)
		os.Exit(1)
	}

	brokerClient, err := broker.Connect(ctx, *natsURL)
	if err != nil {
		logger.Error("NATS", "ошибка", err)
		os.Exit(1)
	}
	defer brokerClient.Close()

	go broker.Relay(ctx, outbox.New(db), brokerClient.JS, "payments", logger)

	consumer, err := brokerClient.EnsureConsumer(ctx, "payments", model.TopicPaymentRequested)
	if err != nil {
		logger.Error("консьюмер оплат", "ошибка", err)
		os.Exit(1)
	}
	go payments.ConsumePayments(ctx, store, consumer, logger)

	handler := payments.NewServer(store).Handler()
	if err := httpx.Serve(ctx, *addr, handler, logger); err != nil {
		logger.Error("сервис оплат остановлен", "ошибка", err)
		os.Exit(1)
	}
}
