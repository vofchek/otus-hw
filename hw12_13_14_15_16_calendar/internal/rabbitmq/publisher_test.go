package rabbitmq

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/storage"
)

const (
	testExchange   = "events"
	testEventTitle = "Встреча"
	testEventID1   = "event-1"
	testQueue      = "notifications"
	testRoutingKey = "users.#"
)

type testLogger struct{}

func (testLogger) Info(string)  {}
func (testLogger) Error(string) {}
func (testLogger) Debug(string) {}

func TestNewPublisher(t *testing.T) {
	t.Parallel()

	t.Run("empty url", func(t *testing.T) {
		t.Parallel()

		_, err := NewPublisher(testLogger{}, "", testExchange)
		require.Error(t, err)
	})

	t.Run("empty exchange", func(t *testing.T) {
		t.Parallel()

		_, err := NewPublisher(testLogger{}, "amqp://guest:guest@127.0.0.1:5672/", "")
		require.Error(t, err)
	})

	t.Run("valid config", func(t *testing.T) {
		t.Parallel()

		publisher, err := NewPublisher(testLogger{}, "amqp://guest:guest@127.0.0.1:5672/", testExchange)
		require.NoError(t, err)
		require.NotNil(t, publisher)
	})
}

func TestPublishIntegration(t *testing.T) {
	dsn, ok := os.LookupEnv("TEST_RABBITMQ_DSN")
	if !ok {
		t.Skip("no TEST_RABBITMQ_DSN")
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	exchange := "test.publish.events." + suffix
	queue := "test.publish.notifications." + suffix
	routingKey := "users.*"

	publisher, err := NewPublisher(testLogger{}, dsn, exchange)
	require.NoError(t, err)
	require.NoError(t, publisher.Connect())
	defer func() { _ = publisher.Close() }()

	conn, err := amqp.Dial(dsn)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	ch, err := conn.Channel()
	require.NoError(t, err)
	defer func() { _ = ch.Close() }()

	_, err = ch.QueueDeclare(queue, true, false, false, false, nil)
	require.NoError(t, err)
	require.NoError(t, ch.QueueBind(queue, routingKey, exchange, false, nil))

	deliveries, err := ch.Consume(queue, "test-publisher-consumer", true, false, false, false, nil)
	require.NoError(t, err)

	onDate := time.Date(2026, time.December, 4, 10, 0, 0, 0, time.UTC)
	event := storage.Event{
		ID:               testEventID1,
		Title:            testEventTitle,
		OnDate:           onDate,
		Duration:         time.Hour,
		Description:      "длинное описание, которое не нужно рассыльщику",
		UserID:           42,
		NotificateBefore: 15 * time.Minute,
	}

	err = publisher.Publish(context.Background(), "users.42", event)
	require.NoError(t, err)

	select {
	case delivery := <-deliveries:
		assert.Equal(t, "application/json", delivery.ContentType)
		assert.Equal(t, event.ID, delivery.MessageId)

		var notification Notification
		require.NoError(t, json.Unmarshal(delivery.Body, &notification))
		assert.Equal(t, Notification{
			EventID: event.ID,
			Title:   event.Title,
			OnDate:  onDate,
			UserID:  event.UserID,
		}, notification)

		var raw map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(delivery.Body, &raw))
		require.Len(t, raw, 4)
		assert.NotContains(t, raw, "description")
		assert.NotContains(t, raw, "duration")
		assert.NotContains(t, raw, "notificateBefore")
	case <-time.After(5 * time.Second):
		t.Fatal("notification was not published to queue")
	}
}

func TestPublishMarshalError(t *testing.T) {
	t.Parallel()

	// ненулевой канал нужен, чтобы Publish дошёл до сериализации уведомления.
	publisher := &Publisher{ch: &amqp.Channel{}, exchange: testExchange, logg: testLogger{}}

	event := storage.Event{
		ID: testEventID1,
		// time.Time вне диапазона [0, 9999] не сериализуется в JSON.
		OnDate: time.Date(10000, time.January, 1, 0, 0, 0, 0, time.UTC),
	}

	err := publisher.Publish(context.Background(), "users.1", event)
	require.Error(t, err)
	require.Contains(t, err.Error(), "marshal notification")
	require.Contains(t, err.Error(), testEventID1)
}

func TestClosePublisher(t *testing.T) {
	t.Parallel()

	publisher, err := NewPublisher(testLogger{}, "amqp://guest:guest@127.0.0.1:5672/", testExchange)
	require.NoError(t, err)

	require.NoError(t, publisher.Close())
	// повторное закрытие не должно паниковать
	require.NoError(t, publisher.Close())
}

func TestPublishErrorsIntegration(t *testing.T) {
	t.Parallel()

	event := storage.Event{ID: testEventID1, UserID: 1}

	t.Run("not connected", func(t *testing.T) {
		t.Parallel()

		publisher := &Publisher{exchange: testExchange, logg: testLogger{}}
		err := publisher.Publish(context.Background(), "users.1", event)
		require.Error(t, err)
		require.Contains(t, err.Error(), "not connected")
	})

	t.Run("closed channel publish error", func(t *testing.T) {
		dsn, ok := os.LookupEnv("TEST_RABBITMQ_DSN")
		if !ok {
			t.Skip("no TEST_RABBITMQ_DSN")
		}

		suffix := fmt.Sprintf("%d", time.Now().UnixNano())
		publisher, err := NewPublisher(testLogger{}, dsn, "test.publish.err."+suffix)
		require.NoError(t, err)
		require.NoError(t, publisher.Connect())
		defer func() { _ = publisher.Close() }()

		require.NoError(t, publisher.ch.Close())

		err = publisher.Publish(context.Background(), "users.1", event)
		require.Error(t, err)
		require.Contains(t, err.Error(), testEventID1)
		require.Contains(t, err.Error(), "users.1")
	})
}

func TestClosePublisherIntegration(t *testing.T) {
	dsn, ok := os.LookupEnv("TEST_RABBITMQ_DSN")
	if !ok {
		t.Skip("no TEST_RABBITMQ_DSN")
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	publisher, err := NewPublisher(testLogger{}, dsn, "test.publish.close."+suffix)
	require.NoError(t, err)
	require.NoError(t, publisher.Connect())

	require.NoError(t, publisher.Close())
	assert.Nil(t, publisher.ch)
	assert.Nil(t, publisher.conn)

	// Повторное закрытие не должно паниковать.
	require.NoError(t, publisher.Close())
}
