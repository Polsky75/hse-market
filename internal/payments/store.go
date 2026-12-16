package payments

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"

	"github.com/Polsky75/vyshmarket/internal/model"
)

//go:embed schema.sql
var schema string

var (
	ErrAccountExists   = errors.New("счёт уже существует")
	ErrAccountNotFound = errors.New("счёт не найден")
)

type Store interface {
	CreateAccount(ctx context.Context, userID string) (model.Account, error)
	GetAccount(ctx context.Context, userID string) (model.Account, error)
	TopUp(ctx context.Context, userID string, amount int64) (model.Account, error)
}

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) Migrate(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, schema)
	return err
}

func (s *PostgresStore) CreateAccount(ctx context.Context, userID string) (model.Account, error) {
	var account model.Account
	err := s.db.QueryRowContext(
		ctx,
		`INSERT INTO accounts (user_id) VALUES ($1)
		 ON CONFLICT (user_id) DO NOTHING
		 RETURNING user_id, balance, created_at`,
		userID,
	).Scan(&account.UserID, &account.Balance, &account.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Account{}, ErrAccountExists
	}
	if err != nil {
		return model.Account{}, fmt.Errorf("создать счёт: %w", err)
	}
	return account, nil
}

func (s *PostgresStore) GetAccount(ctx context.Context, userID string) (model.Account, error) {
	var account model.Account
	err := s.db.QueryRowContext(
		ctx,
		`SELECT user_id, balance, created_at FROM accounts WHERE user_id = $1`,
		userID,
	).Scan(&account.UserID, &account.Balance, &account.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Account{}, ErrAccountNotFound
	}
	if err != nil {
		return model.Account{}, fmt.Errorf("прочитать счёт: %w", err)
	}
	return account, nil
}

func (s *PostgresStore) TopUp(ctx context.Context, userID string, amount int64) (model.Account, error) {
	var account model.Account
	err := s.db.QueryRowContext(
		ctx,
		`UPDATE accounts SET balance = balance + $1 WHERE user_id = $2
		 RETURNING user_id, balance, created_at`,
		amount, userID,
	).Scan(&account.UserID, &account.Balance, &account.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Account{}, ErrAccountNotFound
	}
	if err != nil {
		return model.Account{}, fmt.Errorf("пополнить счёт: %w", err)
	}
	return account, nil
}
