package rabbitmq

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/storage"
)

type captureLogger struct {
	mu    sync.Mutex
	infos []string
	errs  []string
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
		done <- consumer.Consume(ctx)
	}()

	require.Eventually(t, func() bool {
		return logg.containsInfo("started consuming queue")
	}, 5*time.Second, 50*time.Millisecond)

	event := storage.Event{
		ID:     "event-1",
		Title:  "Встреча",
		OnDate: time.Date(2026, time.December, 4, 10, 0, 0, 0, time.UTC),
		UserID: 42,
	}

	err = publisher.Publish(context.Background(), "users.42", event)
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		return logg.containsInfo("eventId=event-1")
	}, 5*time.Second, 50*time.Millisecond)

	assert.True(t, logg.containsInfo("userId=42"))
	assert.True(t, logg.containsInfo("title=\"Встреча\""))
	assert.True(t, logg.containsInfo("onDate=2026-12-04T10:00:00Z"))

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("consumer did not stop")
	}
}
