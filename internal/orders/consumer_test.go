package orders_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"github.com/Polsky75/vyshmarket/internal/model"
	"github.com/Polsky75/vyshmarket/internal/orders"
)

type statusStore struct {
	id     int64
	status model.OrderStatus
	err    error
}

func (s *statusStore) SetOrderStatus(ctx context.Context, id int64, status model.OrderStatus) error {
	s.id = id
	s.status = status
	return s.err
}

func TestHandleResult(t *testing.T) {
	cases := []struct {
		name       string
		data       string
		wantStatus model.OrderStatus
	}{
		{"успех", `{"order_id":5,"user_id":"u1","amount":100,"success":true}`, model.OrderFinished},
		{"неуспех", `{"order_id":5,"user_id":"u1","amount":100,"success":false}`, model.OrderCancelled},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			store := &statusStore{}
			parsed, err := orders.HandleResult(context.Background(), store, []byte(test.data))
			if err != nil || !parsed {
				t.Fatalf("HandleResult: parsed=%v err=%v", parsed, err)
			}
			if store.id != 5 {
				t.Errorf("номер заказа = %d, ожидался 5", store.id)
			}
			if store.status != test.wantStatus {
				t.Errorf("статус = %q, ожидался %q", store.status, test.wantStatus)
			}
		})
	}
}

func TestHandleResultBadJSON(t *testing.T) {
	store := &statusStore{}
	parsed, err := orders.HandleResult(context.Background(), store, []byte("not json"))
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if parsed {
		t.Error("parsed = true, ожидалось false")
	}
	if store.id != 0 {
		t.Error("хранилище не должно вызываться при битом JSON")
	}
}

func TestHandleResultStoreError(t *testing.T) {
	store := &statusStore{err: errors.New("boom")}
	parsed, err := orders.HandleResult(context.Background(), store, []byte(`{"order_id":5,"success":true}`))
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if !parsed {
		t.Error("parsed = false, ожидалось true")
	}
}

type fakeConsumer struct {
	jetstream.Consumer
	handler    jetstream.MessageHandler
	consumeErr error
}

func (c *fakeConsumer) Consume(
	handler jetstream.MessageHandler,
	opts ...jetstream.PullConsumeOpt,
) (jetstream.ConsumeContext, error) {
	if c.consumeErr != nil {
		return nil, c.consumeErr
	}
	c.handler = handler
	return nil, nil
}

type fakeMsg struct {
	jetstream.Msg
	data   []byte
	acked  bool
	termed bool
	naked  bool
}

func (m *fakeMsg) Data() []byte { return m.data }

func (m *fakeMsg) Ack() error {
	m.acked = true
	return nil
}

func (m *fakeMsg) Term() error {
	m.termed = true
	return nil
}

func (m *fakeMsg) NakWithDelay(delay time.Duration) error {
	m.naked = true
	return nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestConsumeResultsAck(t *testing.T) {
	store := &statusStore{}
	consumer := &fakeConsumer{}

	orders.ConsumeResults(context.Background(), store, consumer, testLogger())
	if consumer.handler == nil {
		t.Fatal("обработчик не зарегистрирован")
	}

	message := &fakeMsg{data: []byte(`{"order_id":5,"success":true}`)}
	consumer.handler(message)

	if !message.acked {
		t.Error("сообщение не подтверждено")
	}
	if store.status != model.OrderFinished {
		t.Errorf("статус = %q, ожидался FINISHED", store.status)
	}
}

func TestConsumeResultsBadJSON(t *testing.T) {
	store := &statusStore{}
	consumer := &fakeConsumer{}

	orders.ConsumeResults(context.Background(), store, consumer, testLogger())
	message := &fakeMsg{data: []byte("not json")}
	consumer.handler(message)

	if !message.termed {
		t.Error("сообщение не отклонено")
	}
	if message.acked {
		t.Error("сообщение не должно подтверждаться")
	}
	if store.id != 0 {
		t.Error("хранилище не должно вызываться")
	}
}

func TestConsumeResultsStoreError(t *testing.T) {
	store := &statusStore{err: errors.New("boom")}
	consumer := &fakeConsumer{}

	orders.ConsumeResults(context.Background(), store, consumer, testLogger())
	message := &fakeMsg{data: []byte(`{"order_id":5,"success":true}`)}
	consumer.handler(message)

	if !message.naked {
		t.Error("сообщение должно быть возвращено в очередь")
	}
	if message.acked {
		t.Error("сообщение не должно подтверждаться")
	}
}

func TestConsumeResultsSubscribeError(t *testing.T) {
	consumer := &fakeConsumer{consumeErr: errors.New("boom")}
	orders.ConsumeResults(context.Background(), &statusStore{}, consumer, testLogger())
}
