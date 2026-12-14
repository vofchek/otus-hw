package sender

import (
	"context"
	"fmt"
	"time"

	"github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/rabbitmq"
)

type Logger interface {
	Debug(msg string)
	Info(msg string)
	Error(msg string)
}

type Sender struct {
	logger   Logger
	storage  Storage
	consumer EventConsumer
}

type EventConsumer interface {
	Consume(ctx context.Context, onNotificationRecieved rabbitmq.NotificationHandler) error
}

type Storage interface {
	Connect(ctx context.Context) error
	Close(ctx context.Context) error
	UpdateSended(ctx context.Context, eventID string) (bool, error)
}

func New(storage Storage, consumer EventConsumer, logger Logger) *Sender {
	return &Sender{
		logger,
		storage,
		consumer,
	}
}

func (s *Sender) Start(ctx context.Context) error {
	return s.consumer.Consume(ctx, s.HandleNotification)
}

func (s *Sender) HandleNotification(ctx context.Context, notification rabbitmq.Notification) error {
	s.logger.Info(fmt.Sprintf(
		"notification: eventId=%s, userId=%d, title=%q, onDate=%s",
		notification.EventID,
		notification.UserID,
		notification.Title,
		notification.OnDate.Format(time.DateTime),
	))

	_, err := s.storage.UpdateSended(ctx, notification.EventID)

	return err
}
