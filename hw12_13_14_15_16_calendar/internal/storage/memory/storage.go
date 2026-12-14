package memorystorage

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	storage "github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/storage"
)

// храним мапу объектов событий.
type Storage struct {
	storage map[string]storage.Event
	mu      sync.RWMutex
}

func New() *Storage {
	return &Storage{
		mu:      sync.RWMutex{},
		storage: make(map[string]storage.Event),
	}
}

func (s *Storage) Connect(_ context.Context) error {
	return nil
}

func (s *Storage) Close(_ context.Context) error {
	return nil
}

func (s *Storage) Add(_ context.Context, event storage.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	err := s.assertEventValid(&event)
	if err != nil {
		return err
	}

	s.storage[event.ID] = event
	return nil
}

func (s *Storage) Update(_ context.Context, event storage.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	err := s.assertEventValid(&event)
	if err != nil {
		return err
	}

	_, exists := s.storage[event.ID]
	if !exists {
		return storage.ErrNotFound
	}

	s.storage[event.ID] = event
	return nil
}

func (s *Storage) Delete(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, exists := s.storage[id]
	if !exists {
		return storage.ErrNotFound
	}

	delete(s.storage, id)
	return nil
}

func (s *Storage) GetByID(_ context.Context, id string) (*storage.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	event, ok := s.storage[id]
	if !ok {
		return nil, storage.ErrNotFound
	}

	return &event, nil
}

func (s *Storage) GetAll(_ context.Context) ([]storage.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	r := make([]storage.Event, len(s.storage))
	i := 0
	for _, v := range s.storage {
		r[i] = v
		i++
	}
	return r, nil
}

func (s *Storage) GetByPeriod(_ context.Context, userID int, from, to time.Time) ([]storage.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	r := make([]storage.Event, 0)
	for _, v := range s.storage {
		if !v.OnDate.Before(from) && !v.OnDate.After(to) && v.UserID == userID {
			r = append(r, v)
		}
	}
	slices.SortFunc(r, func(a, b storage.Event) int {
		return a.OnDate.Compare(b.OnDate)
	})
	return r, nil
}

func (s *Storage) GetBeforeDate(_ context.Context, date time.Time) ([]storage.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	r := make([]storage.Event, 0)
	for _, v := range s.storage {
		if !v.OnDate.After(date) {
			r = append(r, v)
		}
	}
	slices.SortFunc(r, func(a, b storage.Event) int {
		return a.OnDate.Compare(b.OnDate)
	})
	return r, nil
}

func (s *Storage) DeleteMany(_ context.Context, ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, id := range ids {
		delete(s.storage, id)
	}

	return nil
}

// GetReadyToNotification возвращает события, время уведомления о которых уже наступило.
// Время уведомления рассчитывается как OnDate - NotificateBefore.
func (s *Storage) GetReadyToNotification(_ context.Context, notifyAt time.Time) ([]storage.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	r := make([]storage.Event, 0)
	for _, v := range s.storage {
		if v.NotifiedAt != nil && !v.NotifiedAt.IsZero() {
			continue
		}

		notifyTime := v.OnDate.Add(-v.NotificateBefore)
		if !notifyTime.After(notifyAt) {
			r = append(r, v)
		}
	}
	slices.SortFunc(r, func(a, b storage.Event) int {
		return a.OnDate.Compare(b.OnDate)
	})
	return r, nil
}

// обновление даты уведомления пользователя о событии.
func (s *Storage) UpdateNotified(
	_ context.Context,
	eventID string,
	notifiedAt time.Time,
) (updated bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, exists := s.storage[eventID]
	if !exists {
		return false, storage.ErrNotFound
	}

	if e.NotifiedAt != nil && !e.NotifiedAt.IsZero() {
		return false, nil
	}

	e.NotifiedAt = &notifiedAt
	s.storage[e.ID] = e
	return true, nil
}

// обновление флага отправки события.
func (s *Storage) UpdateSended(_ context.Context, eventID string) (updated bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, exists := s.storage[eventID]
	if !exists {
		return false, storage.ErrNotFound
	}

	if e.IsSended {
		return false, nil
	}

	e.IsSended = true
	s.storage[e.ID] = e
	return true, nil
}

func (s *Storage) assertEventValid(event *storage.Event) error {
	if len(event.ID) == 0 {
		return fmt.Errorf("event id is empty")
	}

	if event.UserID <= 0 {
		return storage.ErrUserIDRequired
	}

	if event.OnDate.IsZero() {
		return storage.ErrOnDateRequired
	}

	if event.Duration <= 0 {
		return storage.ErrDurationRequired
	}

	for _, e := range s.storage {
		if e.UserID != event.UserID || e.ID == event.ID {
			continue
		}

		eStart := e.OnDate
		eEnd := e.OnDate.Add(e.Duration)
		eventStart := event.OnDate
		eventEnd := event.OnDate.Add(event.Duration)

		intersected := eStart.Compare(eventEnd) < 0 && eEnd.Compare(eventStart) > 0
		if intersected {
			return fmt.Errorf(
				"%w, intersection with event: {ID: %s, OnDate: %s, Duration: %s}",
				storage.ErrDateBusy,
				e.ID,
				e.OnDate,
				e.Duration,
			)
		}
	}

	return nil
}
