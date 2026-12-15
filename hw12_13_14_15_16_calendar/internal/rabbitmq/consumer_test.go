package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/storage"
)

type captureLogger struct {
	mu     sync.Mutex
	infos  []string
	errs   []string
	debugs []string
}

func (l *captureLogger) Info(msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.infos = append(l.infos, msg)
}

func (l *captureLogger) Error(msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.errs = append(l.errs, msg)
}

func (l *captureLogger) Debug(msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.debugs = append(l.debugs, msg)
}

func (l *captureLogger) containsInfo(substr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, msg := range l.infos {
		if strings.Contains(msg, substr) {
			return true
		}
	}
	return false
}

func (l *captureLogger) containsDebug(substr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, msg := range l.debugs {
		if strings.Contains(msg, substr) {
			return true
		}
	}
	return false
}

type ackCall struct {
	tag      uint64
	multiple bool
}

type nackCall struct {
	tag      uint64
	multiple bool
	requeue  bool
}

type fakeAcknowledger struct {
	mu      sync.Mutex
	acks    []ackCall
	nacks   []nackCall
	ackErr  error
	nackErr error
	onAck   func()
}

func (f *fakeAcknowledger) Ack(tag uint64, multiple bool) error {
	f.mu.Lock()
	f.acks = append(f.acks, ackCall{tag: tag, multiple: multiple})
	f.mu.Unlock()

	if f.onAck != nil {
		f.onAck()
	}

	return f.ackErr
}

func (f *fakeAcknowledger) Nack(tag uint64, multiple, requeue bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.nacks = append(f.nacks, nackCall{tag: tag, multiple: multiple, requeue: requeue})
	return f.nackErr
}

func (f *fakeAcknowledger) Reject(uint64, bool) error { return nil }

type stepRecorder struct {
	mu    sync.Mutex
	steps []string
}

func (r *stepRecorder) Info(string)  { r.add("info") }
func (r *stepRecorder) Error(string) { r.add("error") }
func (r *stepRecorder) Debug(string) { r.add("debug") }

func (r *stepRecorder) add(step string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.steps = append(r.steps, step)
}

func (r *stepRecorder) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.steps...)
}

func noopHandler(context.Context, Notification) error { return nil }

func TestNewConsumer(t *testing.T) {
	t.Parallel()

	const url = "amqp://guest:guest@127.0.0.1:5672/"

	tests := []struct {
		name       string
		url        string
		exchange   string
		queue      string
		routingKey string
	}{
		{name: "empty url", exchange: testExchange, queue: testQueue, routingKey: testRoutingKey},
		{name: "empty exchange", url: url, queue: testQueue, routingKey: testRoutingKey},
		{name: "empty queue", url: url, exchange: testExchange, routingKey: testRoutingKey},
		{name: "empty routing key", url: url, exchange: testExchange, queue: testQueue},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := NewConsumer(testLogger{}, tt.url, tt.exchange, tt.queue, tt.routingKey)
			require.Error(t, err)
		})
	}

	t.Run("valid config", func(t *testing.T) {
		t.Parallel()

		consumer, err := NewConsumer(testLogger{}, url, "events", "notifications", "users.#")
		require.NoError(t, err)
		require.NotNil(t, consumer)
	})
}

func TestConsumerConsumeWithoutConnection(t *testing.T) {
	t.Parallel()

	consumer := &Consumer{logg: testLogger{}}

	err := consumer.Consume(context.Background(), noopHandler)
	require.Error(t, err)
	require.Contains(t, err.Error(), "not connected")
}

func TestConsumerClose(t *testing.T) {
	t.Parallel()

	consumer := &Consumer{logg: testLogger{}}

	require.NoError(t, consumer.Close())
	// повторное закрытие не должно паниковать
	require.NoError(t, consumer.Close())
}

func TestConsumerHandle(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	notification := Notification{
		EventID: "event-1",
		Title:   testEventTitle,
		OnDate:  time.Date(2026, time.December, 1, 10, 0, 0, 0, time.UTC),
		UserID:  42,
	}
	validBody, err := json.Marshal(notification)
	require.NoError(t, err)

	t.Run("valid notification is handled and acked", func(t *testing.T) {
		t.Parallel()

		logg := &captureLogger{}
		ack := &fakeAcknowledger{}
		consumer := &Consumer{logg: logg}

		var handled Notification
		handler := func(_ context.Context, n Notification) error {
			handled = n

			return nil
		}

		err := consumer.handle(ctx, amqp.Delivery{
			Acknowledger: ack,
			DeliveryTag:  7,
			Body:         validBody,
		}, handler)
		require.NoError(t, err)

		require.Equal(t, notification, handled)

		require.Len(t, ack.acks, 1)
		require.Equal(t, uint64(7), ack.acks[0].tag)
		require.False(t, ack.acks[0].multiple)
		require.Empty(t, ack.nacks)
	})

	t.Run("invalid notification is nacked without requeue", func(t *testing.T) {
		t.Parallel()

		logg := &captureLogger{}
		ack := &fakeAcknowledger{}
		consumer := &Consumer{logg: logg}

		handler := func(context.Context, Notification) error {
			t.Fatal("handler must not be called for invalid notification")

			return nil
		}

		err := consumer.handle(ctx, amqp.Delivery{
			Acknowledger: ack,
			DeliveryTag:  8,
			Body:         []byte(`{"eventId":`),
		}, handler)
		require.Error(t, err)
		require.Contains(t, err.Error(), "decode notification")

		require.Empty(t, ack.acks)
		require.Len(t, ack.nacks, 1)
		require.Equal(t, uint64(8), ack.nacks[0].tag)
		require.False(t, ack.nacks[0].multiple)
		require.False(t, ack.nacks[0].requeue)

		require.True(t, logg.containsDebug("[queue message]"))
	})

	t.Run("handler error is nacked without requeue", func(t *testing.T) {
		t.Parallel()

		handlerErr := errors.New("handler failed")
		ack := &fakeAcknowledger{}
		consumer := &Consumer{logg: testLogger{}}

		handler := func(context.Context, Notification) error {
			return handlerErr
		}

		err := consumer.handle(ctx, amqp.Delivery{
			Acknowledger: ack,
			DeliveryTag:  9,
			Body:         validBody,
		}, handler)
		require.ErrorIs(t, err, handlerErr)
		require.Contains(t, err.Error(), "handler error")

		require.Empty(t, ack.acks)
		require.Len(t, ack.nacks, 1)
		require.Equal(t, uint64(9), ack.nacks[0].tag)
		require.False(t, ack.nacks[0].multiple)
		require.False(t, ack.nacks[0].requeue)
	})
}

func TestConsumerHandleAckNack(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	notification := Notification{
		EventID: "event-1",
		Title:   testEventTitle,
		OnDate:  time.Date(2026, time.December, 1, 10, 0, 0, 0, time.UTC),
		UserID:  42,
	}
	validBody, err := json.Marshal(notification)
	require.NoError(t, err)

	t.Run("ack error is returned", func(t *testing.T) {
		t.Parallel()

		ackErr := errors.New("ack failed")
		ack := &fakeAcknowledger{ackErr: ackErr}
		consumer := &Consumer{logg: testLogger{}}

		err := consumer.handle(ctx, amqp.Delivery{
			Acknowledger: ack,
			DeliveryTag:  1,
			Body:         validBody,
		}, noopHandler)
		require.Error(t, err)
		require.ErrorIs(t, err, ackErr)
	})

	t.Run("nack error is returned", func(t *testing.T) {
		t.Parallel()

		nackErr := errors.New("nack failed")
		ack := &fakeAcknowledger{nackErr: nackErr}
		consumer := &Consumer{logg: testLogger{}}

		err := consumer.handle(ctx, amqp.Delivery{
			Acknowledger: ack,
			DeliveryTag:  1,
			Body:         []byte(`{"eventId":`),
		}, noopHandler)
		require.Error(t, err)
		require.ErrorIs(t, err, nackErr)
		require.Contains(t, err.Error(), "cant nack poisoned message")
	})

	t.Run("ack happens after logging and handling", func(t *testing.T) {
		t.Parallel()

		recorder := &stepRecorder{}
		ack := &fakeAcknowledger{onAck: func() { recorder.add("ack") }}
		consumer := &Consumer{logg: recorder}

		handler := func(context.Context, Notification) error {
			recorder.add("handle")

			return nil
		}

		err := consumer.handle(ctx, amqp.Delivery{
			Acknowledger: ack,
			DeliveryTag:  1,
			Body:         validBody,
		}, handler)
		require.NoError(t, err)
		require.Equal(t, []string{"debug", "handle", "ack"}, recorder.snapshot())
	})
}

func TestConsumerConsumeIntegration(t *testing.T) {
	dsn, ok := os.LookupEnv("TEST_RABBITMQ_DSN")
	if !ok {
		t.Skip("no TEST_RABBITMQ_DSN")
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	exchange := "test.events." + suffix
	queue := "test.notifications." + suffix
	routingKey := "users.#"

	logg := &captureLogger{}
	consumer, err := NewConsumer(logg, dsn, exchange, queue, routingKey)
	require.NoError(t, err)
	require.NoError(t, consumer.Connect())
	defer func() { _ = consumer.Close() }()

	publisher, err := NewPublisher(testLogger{}, dsn, exchange)
	require.NoError(t, err)
	require.NoError(t, publisher.Connect())
	defer func() { _ = publisher.Close() }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- consumer.Consume(ctx, func(_ context.Context, notification Notification) error {
			logg.Info(fmt.Sprintf(
				"notification: eventId=%s, userId=%d, title=%q, onDate=%s",
				notification.EventID,
				notification.UserID,
				notification.Title,
				notification.OnDate.Format(time.DateTime),
			))

			return nil
		})
	}()

	require.Eventually(t, func() bool {
		return logg.containsInfo("started consuming queue")
	}, 5*time.Second, 50*time.Millisecond)

	testUserID := 2
	testDate := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	event := storage.Event{
		ID:     testEventID1,
		Title:  testEventTitle,
		OnDate: testDate,
		UserID: testUserID,
	}

	err = publisher.Publish(context.Background(), "users.2", event)
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		return logg.containsInfo("eventId=event-1")
	}, 5*time.Second, 50*time.Millisecond)

	assert.True(t, logg.containsInfo(fmt.Sprintf("userId=%d", testUserID)))
	assert.True(t, logg.containsInfo(fmt.Sprintf("title=\"%s\"", testEventTitle)))
	assert.True(t, logg.containsInfo(fmt.Sprintf("onDate=%s", testDate.Format(time.DateTime))))

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("consumer did not stop")
	}
}
