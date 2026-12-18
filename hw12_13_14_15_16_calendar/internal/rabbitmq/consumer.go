package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
)

const consumerTag = "calendar-sender"

type NotificationHandler func(ctx context.Context, notification Notification) error

// Consumer читает уведомления из очереди RabbitMQ.
type Consumer struct {
	conn       *amqp.Connection
	ch         *amqp.Channel
	url        string
	exchange   string
	queue      string
	routingKey string
	logg       Logger
}

func NewConsumer(logg Logger, url, exchange, queue, routingKey string) (*Consumer, error) {
	if url == "" {
		return nil, errors.New("rabbitmq url is empty")
	}
	if exchange == "" {
		return nil, errors.New("rabbitmq exchange is empty")
	}
	if queue == "" {
		return nil, errors.New("rabbitmq queue is empty")
	}
	if routingKey == "" {
		return nil, errors.New("rabbitmq routing key is empty")
	}

	return &Consumer{
		url:        url,
		exchange:   exchange,
		queue:      queue,
		routingKey: routingKey,
		logg:       logg,
	}, nil
}

func (c *Consumer) Connect() error {
	conn, err := amqp.Dial(c.url)
	if err != nil {
		return fmt.Errorf("connect to rabbitmq: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("open rabbitmq channel: %w", err)
	}

	// prefetch в 1 запись.
	if err := ch.Qos(1, 0, false); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("set qos rabbitmq channel: %w", err)
	}

	if err := ch.ExchangeDeclare(c.exchange, exchangeType, true, false, false, false, nil); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("declare exchange %q: %w", c.exchange, err)
	}

	queue, err := ch.QueueDeclare(c.queue, true, false, false, false, nil)
	if err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("declare queue %q: %w", c.queue, err)
	}

	if err := ch.QueueBind(queue.Name, c.routingKey, c.exchange, false, nil); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("bind queue %q with key %q: %w", queue.Name, c.routingKey, err)
	}

	c.conn = conn
	c.ch = ch
	c.logg.Info(fmt.Sprintf(
		"connected to rabbitmq, exchange %q, queue %q, routing key %q",
		c.exchange,
		c.queue,
		c.routingKey,
	))

	return nil
}

func (c *Consumer) Close() error {
	var errs []error

	if c.ch != nil {
		if err := c.ch.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close rabbitmq channel: %w", err))
		}
		c.ch = nil
	}

	if c.conn != nil {
		if err := c.conn.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close rabbitmq connection: %w", err))
		}
		c.conn = nil
	}

	return errors.Join(errs...)
}

// Consume читает сообщения из очереди до отмены контекста.
func (c *Consumer) Consume(
	ctx context.Context,
	onNotificationRecieved NotificationHandler,
) error {
	if c.ch == nil {
		return errors.New("rabbitmq channel is not connected")
	}

	deliveries, err := c.ch.Consume(c.queue, consumerTag, false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume queue %q: %w", c.queue, err)
	}

	c.logg.Info(fmt.Sprintf("started consuming queue %q", c.queue))

	for {
		select {
		case <-ctx.Done():
			c.logg.Info("stopping consuming queue")

			// noWait=true, чтобы не ждать cancel-ok, пока буфер доставок занят.
			if err := c.ch.Cancel(consumerTag, true); err != nil && !errors.Is(err, amqp.ErrClosed) {
				c.logg.Error(fmt.Sprintf("failed to cancel consumer: %v", err))
			}

			c.logg.Info("stopped consuming queue")
			return nil
		case delivery, ok := <-deliveries:
			if !ok {
				if ctx.Err() != nil {
					return ctx.Err()
				}

				return errors.New("rabbitmq deliveries channel closed")
			}

			if err := c.handle(ctx, delivery, onNotificationRecieved); err != nil {
				c.logg.Error(fmt.Sprintf("failed to handle notification: %v", err))
			}
		}
	}
}

func (c *Consumer) handle(
	ctx context.Context,
	delivery amqp.Delivery,
	onNotificationRecieved NotificationHandler,
) error {
	c.logg.Debug(fmt.Sprintf(
		"[queue message] %s",
		delivery.Body,
	))

	var notification Notification
	if decodeErr := json.Unmarshal(delivery.Body, &notification); decodeErr != nil {
		if nackErr := delivery.Nack(false, false); nackErr != nil {
			return fmt.Errorf("cant nack poisoned message: %w", errors.Join(decodeErr, nackErr))
		}

		return fmt.Errorf("decode notification: %w", decodeErr)
	}

	if handlerErr := onNotificationRecieved(ctx, notification); handlerErr != nil {
		if nackErr := delivery.Nack(false, false); nackErr != nil {
			return fmt.Errorf("cant nack unhanled notification: %w", errors.Join(handlerErr, nackErr))
		}

		return fmt.Errorf("handler error: %w", handlerErr)
	}

	if err := delivery.Ack(false); err != nil {
		return fmt.Errorf("ack failed: %w", err)
	}

	return nil
}
