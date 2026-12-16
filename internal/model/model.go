package model

import "time"

type OrderStatus string

const (
	OrderNew       OrderStatus = "NEW"
	OrderFinished  OrderStatus = "FINISHED"
	OrderCancelled OrderStatus = "CANCELLED"
)

const (
	TopicPaymentRequested = "orders.payment.requested"
	TopicPaymentResult    = "payments.payment.result"
)

type Order struct {
	ID          int64       `json:"id"`
	UserID      string      `json:"user_id"`
	Amount      int64       `json:"amount"`
	Description string      `json:"description"`
	Status      OrderStatus `json:"status"`
	CreatedAt   time.Time   `json:"created_at"`
}

type Account struct {
	UserID    string    `json:"user_id"`
	Balance   int64     `json:"balance"`
	CreatedAt time.Time `json:"created_at"`
}

type PaymentRequested struct {
	OrderID int64  `json:"order_id"`
	UserID  string `json:"user_id"`
	Amount  int64  `json:"amount"`
}

type PaymentResult struct {
	OrderID int64  `json:"order_id"`
	UserID  string `json:"user_id"`
	Amount  int64  `json:"amount"`
	Success bool   `json:"success"`
	Reason  string `json:"reason,omitempty"`
}

type OutboxMessage struct {
	ID      int64
	Topic   string
	Payload []byte
}
