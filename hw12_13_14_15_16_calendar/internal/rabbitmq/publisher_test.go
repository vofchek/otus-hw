package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/storage"
)

type testLogger struct{}

func (testLogger) Info(string)  {}
func (testLogger) Error(string) {}

type publishCall struct {
	exchange  string
	key       string
	mandatory bool
	immediate bool
	msg       amqp.Publishing
}

type fakeChannel struct {
	publishErr error
	calls      []publishCall
	closed     bool
}

func (f *fakeChannel) ExchangeDeclare(string, string, bool, bool, bool, bool, amqp.Table) error {
	return nil
}

func (f *fakeChannel) PublishWithContext(
	_ context.Context,
	exchange, key string,
	mandatory, immediate bool,
	msg amqp.Publishing,
) error {
	f.calls = append(f.calls, publishCall{
		exchange:  exchange,
		key:       key,
		mandatory: mandatory,
		immediate: immediate,
		msg:       msg,
	})

	return f.publishErr
}

func (f *fakeChannel) Close() error {
	f.closed = true
	return nil
}

func TestNewPublisher(t *testing.T) {
	t.Parallel()

	t.Run("empty url", func(t *testing.T) {
		t.Parallel()

		_, err := NewPublisher(testLogger{}, "", "events")
		require.Error(t, err)
	})

	t.Run("empty exchange", func(t *testing.T) {
		t.Parallel()

		_, err := NewPublisher(testLogger{}, "amqp://guest:guest@127.0.0.1:5672/", "")
		require.Error(t, err)
	})

	t.Run("valid config", func(t *testing.T) {
		t.Parallel()

		publisher, err := NewPublisher(testLogger{}, "amqp://guest:guest@127.0.0.1:5672/", "events")
		require.NoError(t, err)
		require.NotNil(t, publisher)
	})
}

func TestPublishNotification(t *testing.T) {
	t.Parallel()

	onDate := time.Date(2026, time.December, 4, 10, 0, 0, 0, time.UTC)
	event := storage.Event{
		ID:               "event-1",
		Title:            "Встреча",
		OnDate:           onDate,
		Duration:         time.Hour,
		Description:      "длинное описание, которое не нужно рассыльщику",
		UserID:           42,
		NotificateBefore: 15 * time.Minute,
	}

	ch := &fakeChannel{}
	publisher := &Publisher{
		ch:       ch,
		exchange: "events",
		logg:     testLogger{},
	}

	err := publisher.Publish(context.Background(), "users.42", event)
	require.NoError(t, err)
	require.Len(t, ch.calls, 1)

	call := ch.calls[0]
	assert.Equal(t, "events", call.exchange)
	assert.Equal(t, "users.42", call.key)
	assert.False(t, call.mandatory)
	assert.False(t, call.immediate)
	assert.Equal(t, "application/json", call.msg.ContentType)
	assert.Equal(t, amqp.Persistent, call.msg.DeliveryMode)
	assert.Equal(t, event.ID, call.msg.MessageId)

	var notification Notification
	require.NoError(t, json.Unmarshal(call.msg.Body, &notification))
	assert.Equal(t, Notification{
		EventID: event.ID,
		Title:   event.Title,
		OnDate:  onDate,
		UserID:  event.UserID,
	}, notification)
	assert.True(t, notification.OnDate.Equal(onDate))

	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(call.msg.Body, &raw))
	require.Len(t, raw, 4)
	assert.Contains(t, raw, "eventId")
	assert.Contains(t, raw, "title")
	assert.Contains(t, raw, "onDate")
	assert.Contains(t, raw, "userId")
	assert.NotContains(t, raw, "description")
	assert.NotContains(t, raw, "duration")
	assert.NotContains(t, raw, "notificateBefore")
}

func TestPublishErrors(t *testing.T) {
	t.Parallel()

	event := storage.Event{ID: "event-1", UserID: 1}

	t.Run("not connected", func(t *testing.T) {
		t.Parallel()

		publisher := &Publisher{exchange: "events", logg: testLogger{}}
		err := publisher.Publish(context.Background(), "users.1", event)
		require.Error(t, err)
		require.Contains(t, err.Error(), "not connected")
	})

	t.Run("channel publish error", func(t *testing.T) {
		t.Parallel()

		ch := &fakeChannel{publishErr: errors.New("broker is unavailable")}
		publisher := &Publisher{ch: ch, exchange: "events", logg: testLogger{}}

		err := publisher.Publish(context.Background(), "users.1", event)
		require.Error(t, err)
		require.ErrorContains(t, err, "broker is unavailable")
		require.Contains(t, err.Error(), "event-1")
		require.Contains(t, err.Error(), "users.1")
	})
}

func TestClosePublisher(t *testing.T) {
	t.Parallel()

	ch := &fakeChannel{}
	publisher := &Publisher{ch: ch}

	require.NoError(t, publisher.Close())
	assert.True(t, ch.closed)
	assert.Nil(t, publisher.ch)

	// Повторное закрытие не должно паниковать.
	require.NoError(t, publisher.Close())
}
