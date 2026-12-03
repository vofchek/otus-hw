package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/storage"
)

// exchangeType — topic, чтобы рассыльщик мог подписаться на все ключи {users.#}.
const exchangeType = amqp.ExchangeTopic

type Logger interface {
	Info(msg string)
	Error(msg string)
}

// Notification — уведомление о событии, которое отправляется в очередь.
// Содержит только те поля, которые нужны рассыльщику.
type Notification struct {
	EventID string    `json:"eventId"`
	Title   string    `json:"title"`
	OnDate  time.Time `json:"onDate"`
	UserID  int       `json:"userId"`
}

// amqpChannel — минимальная часть API *amqp.Channel, которая нужна публикатору.
// Интерфейс позволяет подменять канал в тестах.
type amqpChannel interface {
	ExchangeDeclare(name, kind string, durable, autoDelete, internal, noWait bool, args amqp.Table) error
	PublishWithContext(ctx context.Context, exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error
	Close() error
}

type Publisher struct {
	conn     *amqp.Connection
	ch       amqpChannel
	exchange string
	logg     Logger
	url      string
}

func NewPublisher(logg Logger, url, exchange string) (*Publisher, error) {
	if url == "" {
		return nil, errors.New("rabbitmq url is empty")
	}
	if exchange == "" {
		return nil, errors.New("rabbitmq exchange is empty")
	}

	return &Publisher{url: url, exchange: exchange, logg: logg}, nil
}

func (r *Publisher) Connect() error {
	conn, err := amqp.Dial(r.url)
	if err != nil {
		return fmt.Errorf("connect to rabbitmq: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("open rabbitmq channel: %w", err)
	}

	// ExchangeDeclare идемпотентен: если обменник уже существует с такими же
	// параметрами, ошибки не будет.
	if err := ch.ExchangeDeclare(r.exchange, exchangeType, true, false, false, false, nil); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("declare exchange %q: %w", r.exchange, err)
	}

	r.conn = conn
	r.ch = ch
	r.logg.Info(fmt.Sprintf("connected to rabbitmq, exchange %q", r.exchange))

	return nil
}

func (r *Publisher) Close() error {
	var errs []error

	if r.ch != nil {
		if err := r.ch.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close rabbitmq channel: %w", err))
		}
		r.ch = nil
	}

	if r.conn != nil {
		if err := r.conn.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close rabbitmq connection: %w", err))
		}
		r.conn = nil
	}

	return errors.Join(errs...)
}

func (r *Publisher) Publish(ctx context.Context, key string, event storage.Event) error {
	if r.ch == nil {
		return errors.New("rabbitmq channel is not connected")
	}

	notification := Notification{
		EventID: event.ID,
		Title:   event.Title,
		OnDate:  event.OnDate,
		UserID:  event.UserID,
	}

	body, err := json.Marshal(notification)
	if err != nil {
		return fmt.Errorf("marshal notification for event %q: %w", event.ID, err)
	}

	err = r.ch.PublishWithContext(
		ctx,
		r.exchange,
		key,
		false,
		false,
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			MessageId:    event.ID,
			Body:         body,
		},
	)
	if err != nil {
		return fmt.Errorf("publish event %q with key %q: %w", event.ID, key, err)
	}

	return nil
}
