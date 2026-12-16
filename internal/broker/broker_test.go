package broker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"github.com/Polsky75/vyshmarket/internal/model"
)

type fakeOutbox struct {
	messages   []model.OutboxMessage
	pendingErr error
	markErr    error
	marked     []int64
}

func (f *fakeOutbox) PendingOutbox(ctx context.Context, limit int) ([]model.OutboxMessage, error) {
	if f.pendingErr != nil {
		return nil, f.pendingErr
	}
	messages := f.messages
	f.messages = nil
	return messages, nil
}

func (f *fakeOutbox) MarkPublished(ctx context.Context, id int64) error {
	if f.markErr != nil {
		return f.markErr
	}
	f.marked = append(f.marked, id)
	return nil
}

type fakePublisher struct {
	subjects []string
	payloads [][]byte
	err      error
}

func (f *fakePublisher) Publish(
	ctx context.Context,
	subject string,
	payload []byte,
	opts ...jetstream.PublishOpt,
) (*jetstream.PubAck, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.subjects = append(f.subjects, subject)
	f.payloads = append(f.payloads, payload)
	return &jetstream.PubAck{}, nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestRelayBatchPublishes(t *testing.T) {
	store := &fakeOutbox{messages: []model.OutboxMessage{
		{ID: 1, Topic: model.TopicPaymentRequested, Payload: []byte(`{"order_id":1}`)},
		{ID: 2, Topic: model.TopicPaymentResult, Payload: []byte(`{"order_id":1}`)},
	}}
	publisher := &fakePublisher{}

	relayBatch(context.Background(), store, publisher, "orders", testLogger())

	if len(publisher.subjects) != 2 {
		t.Fatalf("опубликовано = %d, ожидалось 2", len(publisher.subjects))
	}
	if publisher.subjects[0] != model.TopicPaymentRequested {
		t.Errorf("тема = %q, ожидалась %q", publisher.subjects[0], model.TopicPaymentRequested)
	}
	if len(store.marked) != 2 || store.marked[0] != 1 || store.marked[1] != 2 {
		t.Errorf("отмечены = %v, ожидались [1 2]", store.marked)
	}
}

func TestRelayBatchPendingError(t *testing.T) {
	publisher := &fakePublisher{}
	relayBatch(
		context.Background(),
		&fakeOutbox{pendingErr: errors.New("boom")},
		publisher,
		"orders",
		testLogger(),
	)

	if len(publisher.subjects) != 0 {
		t.Errorf("опубликовано = %d, ожидалось 0", len(publisher.subjects))
	}
}

func TestRelayBatchPublishError(t *testing.T) {
	store := &fakeOutbox{
		messages: []model.OutboxMessage{{ID: 1, Topic: model.TopicPaymentRequested, Payload: []byte(`{}`)}},
	}
	publisher := &fakePublisher{err: errors.New("boom")}

	relayBatch(context.Background(), store, publisher, "orders", testLogger())

	if len(store.marked) != 0 {
		t.Errorf("отмечены = %v, ожидалось пусто", store.marked)
	}
}

func TestRelayBatchMarkError(t *testing.T) {
	store := &fakeOutbox{
		messages: []model.OutboxMessage{{ID: 1, Topic: model.TopicPaymentRequested, Payload: []byte(`{}`)}},
		markErr:  errors.New("boom"),
	}
	publisher := &fakePublisher{}

	relayBatch(context.Background(), store, publisher, "orders", testLogger())

	if len(publisher.subjects) != 1 {
		t.Errorf("опубликовано = %d, ожидалось 1", len(publisher.subjects))
	}
	if len(store.marked) != 0 {
		t.Errorf("отмечены = %v, ожидалось пусто", store.marked)
	}
}

func TestRelayStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		Relay(ctx, &fakeOutbox{}, &fakePublisher{}, "orders", testLogger())
		close(done)
	}()

	cancel()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Relay не остановился")
	}
}

func TestConnectUnavailable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if _, err := Connect(ctx, "nats://127.0.0.1:1"); err == nil {
		t.Fatal("ожидалась ошибка подключения")
	}
}

func TestConnectAndConsumer(t *testing.T) {
	url := os.Getenv("TEST_NATS_URL")
	if url == "" {
		t.Skip("TEST_NATS_URL не задан")
	}

	ctx := context.Background()
	client, err := Connect(ctx, url)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer client.Close()

	durable := fmt.Sprintf("test-consumer-%d", time.Now().UnixNano())
	consumer, err := client.EnsureConsumer(ctx, durable, model.TopicPaymentResult)
	if err != nil {
		t.Fatalf("EnsureConsumer: %v", err)
	}
	if consumer == nil {
		t.Fatal("консьюмер не создан")
	}
	if err := client.JS.DeleteConsumer(ctx, streamName, durable); err != nil {
		t.Fatalf("DeleteConsumer: %v", err)
	}
}
