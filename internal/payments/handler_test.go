package payments_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"github.com/Polsky75/vyshmarket/internal/model"
	"github.com/Polsky75/vyshmarket/internal/payments"
)

type fakeProcessor struct {
	messageID string
	event     model.PaymentRequested
	err       error
}

func (f *fakeProcessor) ProcessPayment(
	ctx context.Context,
	messageID string,
	event model.PaymentRequested,
) (bool, error) {
	f.messageID = messageID
	f.event = event
	if f.err != nil {
		return false, f.err
	}
	return true, nil
}

func TestHandlePayment(t *testing.T) {
	processor := &fakeProcessor{}
	parsed, err := payments.HandlePayment(
		context.Background(),
		processor,
		[]byte(`{"order_id":7,"user_id":"u1","amount":100}`),
	)
	if err != nil || !parsed {
		t.Fatalf("HandlePayment: parsed=%v err=%v", parsed, err)
	}
	if processor.messageID != "payment:7" {
		t.Errorf("messageID = %q, ожидался payment:7", processor.messageID)
	}
	if processor.event.OrderID != 7 || processor.event.UserID != "u1" || processor.event.Amount != 100 {
		t.Errorf("событие = %+v", processor.event)
	}
}

func TestHandlePaymentBadJSON(t *testing.T) {
	processor := &fakeProcessor{}
	parsed, err := payments.HandlePayment(context.Background(), processor, []byte("not json"))
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if parsed {
		t.Error("parsed = true, ожидалось false")
	}
	if processor.messageID != "" {
		t.Error("обработчик не должен вызываться при битом JSON")
	}
}

func TestHandlePaymentProcessorError(t *testing.T) {
	processor := &fakeProcessor{err: errors.New("boom")}
	parsed, err := payments.HandlePayment(
		context.Background(),
		processor,
		[]byte(`{"order_id":7,"user_id":"u1","amount":100}`),
	)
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

func TestConsumePaymentsAck(t *testing.T) {
	processor := &fakeProcessor{}
	consumer := &fakeConsumer{}

	payments.ConsumePayments(context.Background(), processor, consumer, testLogger())
	if consumer.handler == nil {
		t.Fatal("обработчик не зарегистрирован")
	}

	message := &fakeMsg{data: []byte(`{"order_id":7,"user_id":"u1","amount":100}`)}
	consumer.handler(message)

	if !message.acked {
		t.Error("сообщение не подтверждено")
	}
	if processor.messageID != "payment:7" {
		t.Errorf("messageID = %q, ожидался payment:7", processor.messageID)
	}
}

func TestConsumePaymentsBadJSON(t *testing.T) {
	consumer := &fakeConsumer{}

	payments.ConsumePayments(context.Background(), &fakeProcessor{}, consumer, testLogger())
	message := &fakeMsg{data: []byte("not json")}
	consumer.handler(message)

	if !message.termed {
		t.Error("сообщение не отклонено")
	}
	if message.acked {
		t.Error("сообщение не должно подтверждаться")
	}
}

func TestConsumePaymentsProcessorError(t *testing.T) {
	processor := &fakeProcessor{err: errors.New("boom")}
	consumer := &fakeConsumer{}

	payments.ConsumePayments(context.Background(), processor, consumer, testLogger())
	message := &fakeMsg{data: []byte(`{"order_id":7,"user_id":"u1","amount":100}`)}
	consumer.handler(message)

	if !message.naked {
		t.Error("сообщение должно быть возвращено в очередь")
	}
	if message.acked {
		t.Error("сообщение не должно подтверждаться")
	}
}

func TestConsumePaymentsSubscribeError(t *testing.T) {
	consumer := &fakeConsumer{consumeErr: errors.New("boom")}
	payments.ConsumePayments(context.Background(), &fakeProcessor{}, consumer, testLogger())
}
