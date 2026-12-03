package scheduler

import (
	"context"
	"fmt"
	"time"

	"github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/storage"
)

type Scheduler struct {
	schedule  Schedule
	logger    Logger
	storage   Storage
	publisher EventPublisher
}

type Logger interface {
	Info(msg string)
	Error(msg string)
}

type Storage interface {
	Connect(ctx context.Context) error
	Close(ctx context.Context) error
	Delete(ctx context.Context, id string) error
	GetReadyToNotification(ctx context.Context, notifyAt time.Time) ([]storage.Event, error)
	GetBeforeDate(ctx context.Context, date time.Time) ([]storage.Event, error)
	DeleteMany(ctx context.Context, ids []string) error
}

type Schedule struct {
	DeleteOld time.Duration
}

type EventPublisher interface {
	Publish(ctx context.Context, key string, event storage.Event) error
}

func New(schedule Schedule, storage Storage, publisher EventPublisher, logger Logger) *Scheduler {
	return &Scheduler{
		schedule,
		logger,
		storage,
		publisher,
	}
}

func (s *Scheduler) Start(ctx context.Context) error {
	if s.schedule.DeleteOld <= 0 {
		return fmt.Errorf("delete old interval must be positive, got %s", s.schedule.DeleteOld)
	}

	s.logger.Info("Scheduler started")

CRON_LOOP:
	for {
		select {
		case <-ctx.Done():
			break CRON_LOOP
		case <-time.After(s.schedule.DeleteOld):
			err := s.RemoveOldEvents(ctx, time.Now())
			if err != nil {
				s.logger.Error(fmt.Sprintf("failed to delete old events, err: %v", err))
				break CRON_LOOP
			}
		case <-time.After(time.Minute):
			err := s.Notify(ctx, time.Now())
			if err != nil {
				s.logger.Error(fmt.Sprintf("failed to send events, err: %v", err))
				break CRON_LOOP
			}
		}
	}

	return nil
}

func (s *Scheduler) RemoveOldEvents(ctx context.Context, date time.Time) error {
	s.logger.Info("Deleting old events")

	events, err := s.storage.GetBeforeDate(ctx, date.AddDate(-1, 0, 0))
	if err != nil {
		return err
	}

	s.logger.Info(fmt.Sprintf("found old events: %d", len(events)))

	if len(events) == 0 {
		return nil
	}

	ids := make([]string, len(events))
	for i, e := range events {
		ids[i] = e.ID
	}

	return s.storage.DeleteMany(ctx, ids)
}

func (s *Scheduler) Notify(ctx context.Context, date time.Time) error {
	s.logger.Info("Search for events")

	events, err := s.storage.GetReadyToNotification(ctx, date)
	if err != nil {
		return err
	}

	s.logger.Info(fmt.Sprintf("found events to notify: %d", len(events)))

	for _, e := range events {
		if err := s.publisher.Publish(ctx, fmt.Sprintf("users.%d", e.UserID), e); err != nil {
			return fmt.Errorf("could not send event, err: %w", err)
		}
	}

	return nil
}
