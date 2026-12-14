package memorystorage

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	storage "github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/storage"
	"go.uber.org/goleak"
)

const testUserID = 1

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestStorage(t *testing.T) {
	t.Parallel()

	t.Run("add event", func(t *testing.T) {
		s := New()

		event := storage.NewEvent()
		event.UserID = testUserID
		event.OnDate = time.Now()
		event.Duration = time.Second * 30

		err := s.Add(context.Background(), *event)
		require.NoError(t, err)

		require.NotEmpty(t, event.ID, "event did not get id")

		foundEvent, err := s.GetByID(context.Background(), event.ID)
		require.NoError(t, err)
		require.EqualValues(t, event, foundEvent)

		event1 := storage.NewEvent()
		event1.UserID = testUserID
		require.ErrorIs(t, s.Add(context.Background(), *event1), storage.ErrOnDateRequired)
	})

	t.Run("update event", func(t *testing.T) {
		s := New()

		event := storage.NewEvent()
		event.UserID = testUserID
		event.Title = "A"
		event.OnDate = time.Now()
		event.Duration = time.Second * 30

		err := s.Add(context.Background(), *event)
		require.NoError(t, err)

		event.Title = "B"

		err = s.Update(context.Background(), *event)
		require.NoError(t, err)

		foundEvent, err := s.GetByID(context.Background(), event.ID)
		require.NoError(t, err)
		require.EqualValues(t, event, foundEvent)
	})

	t.Run("delete event", func(t *testing.T) {
		s := New()

		event := storage.NewEvent()
		event.UserID = testUserID
		event.OnDate = time.Now()
		event.Duration = time.Second * 30
		err := s.Add(context.Background(), *event)
		require.NoError(t, err)

		err = s.Delete(context.Background(), event.ID)
		require.NoError(t, err)

		_, err = s.GetByID(context.Background(), event.ID)
		require.ErrorIs(t, err, storage.ErrNotFound)
	})

	t.Run("get all event", func(t *testing.T) {
		s := New()

		for i := range 10 {
			event := storage.NewEvent()
			event.UserID = testUserID
			event.OnDate = time.Now().Add(time.Hour * time.Duration(i))
			event.Duration = time.Minute * 30

			err := s.Add(context.Background(), *event)
			require.NoError(t, err)
		}

		events, err := s.GetAll(context.Background())
		require.NoError(t, err)

		require.Equal(t, 10, len(events))

		// проверяем что в хранилище разные события, а не одно и тоже или не nil
		ids := make(map[string]string)
		for _, e := range events {
			ids[e.ID] = e.ID
		}

		require.Equal(t, 10, len(ids))
	})

	t.Run("get event in period", func(t *testing.T) {
		var err error

		s := New()

		event := storage.NewEvent()
		event.UserID = testUserID
		event.OnDate = time.Now()
		event.Duration = time.Second * 30
		err = s.Add(context.Background(), *event)
		require.NoError(t, err)

		event1 := storage.NewEvent()
		event1.UserID = testUserID
		event1.OnDate = time.Now().Add(time.Hour * 12)
		event1.Duration = time.Second * 30
		err = s.Add(context.Background(), *event1)
		require.NoError(t, err)

		found, err := s.GetByPeriod(
			context.Background(),
			testUserID,
			time.Now().Add(-1*time.Hour),
			time.Now().Add(time.Hour),
		)
		require.NoError(t, err)

		require.Equal(t, 1, len(found))
		for _, e := range found {
			require.Equal(t, event.ID, e.ID, "found wrong event")
		}
	})
}

func TestErrors(t *testing.T) {
	// пересечение событий для пользователя
	t.Run("Add method generate ErrDateBusy for user", func(t *testing.T) {
		s := New()

		e := storage.NewEvent()
		e.OnDate = time.Now().Add(time.Hour * -12)
		e.Duration = time.Hour * 24
		e.UserID = 1

		require.NoError(t, s.Add(context.Background(), *e))

		eNext := storage.NewEvent()
		eNext.OnDate = time.Now().Add(time.Hour * -3)
		eNext.Duration = time.Minute * 30
		eNext.UserID = 1

		err := s.Add(context.Background(), *eNext)
		require.NotEqual(t, e.ID, eNext.ID, "ids must be different")
		require.ErrorIs(t, err, storage.ErrDateBusy)
	})

	t.Run("Update method generate ErrNotFound by not existing id", func(t *testing.T) {
		s := New()

		e := storage.NewEvent()
		e.OnDate = time.Now().Add(time.Hour * -12)
		e.Duration = time.Hour * 24
		e.UserID = 1

		err := s.Update(context.Background(), *e)
		require.ErrorIs(t, err, storage.ErrNotFound)
	})

	t.Run("Delete method generate ErrNotFound by not existing id", func(t *testing.T) {
		s := New()

		err := s.Delete(context.Background(), "id-not-exists")
		require.ErrorIs(t, err, storage.ErrNotFound)
	})

	t.Run("Update method generate ErrDateBusy for user", func(t *testing.T) {
		s := New()

		e := storage.NewEvent()
		e.OnDate = time.Now().Add(time.Hour * -12)
		e.Duration = time.Hour * 24
		e.UserID = 1

		require.NoError(t, s.Add(context.Background(), *e))

		eNext := storage.NewEvent()
		// через 3 дня
		eNext.OnDate = time.Now().Add(time.Hour * 3 * 24)
		eNext.Duration = time.Minute * 30
		eNext.UserID = 1

		require.NoError(t, s.Add(context.Background(), *eNext))

		eNext.OnDate = time.Now()
		err := s.Update(context.Background(), *eNext)
		require.ErrorIs(t, err, storage.ErrDateBusy)
	})

	t.Run("no ErrDateBusy for different users", func(t *testing.T) {
		s := New()

		e := storage.NewEvent()
		e.OnDate = time.Now().Add(time.Hour * -12)
		e.Duration = time.Hour * 24
		e.UserID = 1

		require.NoError(t, s.Add(context.Background(), *e))

		eNext := storage.NewEvent()
		eNext.OnDate = time.Now().Add(time.Hour * -3)
		eNext.Duration = time.Minute * 30
		eNext.UserID = 2

		require.NotEqual(t, e.ID, eNext.ID, "ids must be different")
		require.NoError(t, s.Add(context.Background(), *eNext))
	})

	t.Run("no ErrDateBusy for close dates", func(t *testing.T) {
		s := New()

		e := storage.NewEvent()
		e.OnDate = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
		e.Duration = time.Hour * 24
		e.UserID = testUserID

		require.NoError(t, s.Add(context.Background(), *e))

		eNext := storage.NewEvent()
		eNext.OnDate = time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
		eNext.Duration = time.Minute * 30
		eNext.UserID = testUserID

		require.NotEqual(t, e.ID, eNext.ID, "ids must be different")
		require.NoError(t, s.Add(context.Background(), *eNext))
	})
}

func TestRequirements(t *testing.T) {
	t.Parallel()

	t.Run("require UserId", func(t *testing.T) {
		s := New()

		event := storage.NewEvent()

		err := s.Add(context.Background(), *event)
		require.ErrorIs(t, err, storage.ErrUserIDRequired)
	})

	t.Run("require Duration", func(t *testing.T) {
		s := New()

		event := storage.NewEvent()
		event.UserID = testUserID
		event.OnDate = time.Now()

		err := s.Add(context.Background(), *event)
		require.ErrorIs(t, err, storage.ErrDurationRequired)
	})
}

func TestConcurrentOperations(t *testing.T) {
	t.Parallel()

	s := New()

	wg := sync.WaitGroup{}

	eventTime := time.Now()
	for i := range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()

			event := storage.NewEvent()
			event.UserID = testUserID + i
			event.OnDate = eventTime
			event.Duration = time.Second * 30

			err := s.Add(context.Background(), *event)
			assert.NoError(t, err)

			event.Title = "this is new title"
			s.Update(context.Background(), *event)

			_, _ = s.GetAll(context.Background())
			_, _ = s.GetByID(context.Background(), event.ID)
		}()
	}
	wg.Wait()

	events, err := s.GetAll(context.Background())
	require.NoError(t, err, "error while getting all events")
	require.Len(t, events, 10, "must be 10 events")

	ids := make(map[string]struct{}, len(events))
	for _, e := range events {
		ids[e.ID] = struct{}{}
	}
	require.Len(t, ids, 10)
}

func TestGetBeforeDate(t *testing.T) {
	t.Parallel()

	s := New()
	ctx := context.Background()
	date := time.Date(2025, 1, 10, 12, 0, 0, 0, time.UTC)

	oldEvent := storage.NewEvent()
	oldEvent.UserID = testUserID
	oldEvent.OnDate = date.Add(-time.Hour)
	oldEvent.Duration = time.Minute
	require.NoError(t, s.Add(ctx, *oldEvent))

	equalEvent := storage.NewEvent()
	equalEvent.UserID = testUserID
	equalEvent.OnDate = date
	equalEvent.Duration = time.Minute
	require.NoError(t, s.Add(ctx, *equalEvent))

	newEvent := storage.NewEvent()
	newEvent.UserID = testUserID
	newEvent.OnDate = date.Add(time.Hour)
	newEvent.Duration = time.Minute
	require.NoError(t, s.Add(ctx, *newEvent))

	events, err := s.GetBeforeDate(ctx, date)
	require.NoError(t, err)
	require.Len(t, events, 2)
	require.Equal(t, oldEvent.ID, events[0].ID)
	require.Equal(t, equalEvent.ID, events[1].ID)
}

func TestDeleteMany(t *testing.T) {
	t.Parallel()

	t.Run("delete existing events", func(t *testing.T) {
		t.Parallel()

		s := New()
		ctx := context.Background()

		event1 := storage.NewEvent()
		event1.UserID = testUserID
		event1.OnDate = time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)
		event1.Duration = time.Minute
		require.NoError(t, s.Add(ctx, *event1))

		event2 := storage.NewEvent()
		event2.UserID = testUserID
		event2.OnDate = time.Date(2025, 1, 1, 11, 0, 0, 0, time.UTC)
		event2.Duration = time.Minute
		require.NoError(t, s.Add(ctx, *event2))

		event3 := storage.NewEvent()
		event3.UserID = testUserID
		event3.OnDate = time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
		event3.Duration = time.Minute
		require.NoError(t, s.Add(ctx, *event3))

		err := s.DeleteMany(ctx, []string{event1.ID, event3.ID})
		require.NoError(t, err)

		found, err := s.GetByID(ctx, event2.ID)
		require.NoError(t, err)
		require.Equal(t, event2.ID, found.ID)
	})

	t.Run("ignore missing ids", func(t *testing.T) {
		t.Parallel()

		s := New()
		ctx := context.Background()

		event := storage.NewEvent()
		event.UserID = testUserID
		event.OnDate = time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)
		event.Duration = time.Minute
		require.NoError(t, s.Add(ctx, *event))

		err := s.DeleteMany(ctx, []string{"missing-id", event.ID})
		require.NoError(t, err)

		_, err = s.GetByID(ctx, event.ID)
		require.ErrorIs(t, err, storage.ErrNotFound)
	})
}

func TestGetReadyToNotification(t *testing.T) {
	t.Parallel()

	s := New()
	ctx := context.Background()
	notifyAt := time.Date(2025, 1, 10, 12, 0, 0, 0, time.UTC)

	pastEvent := storage.NewEvent()
	pastEvent.UserID = testUserID
	pastEvent.OnDate = notifyAt.Add(-2 * time.Hour)
	pastEvent.Duration = time.Minute
	pastEvent.NotificateBefore = 30 * time.Minute
	require.NoError(t, s.Add(ctx, *pastEvent))

	withoutNotificationBefore := storage.NewEvent()
	withoutNotificationBefore.UserID = testUserID
	withoutNotificationBefore.OnDate = notifyAt.Add(-time.Hour)
	withoutNotificationBefore.Duration = time.Minute
	require.NoError(t, s.Add(ctx, *withoutNotificationBefore))

	dueEvent := storage.NewEvent()
	dueEvent.UserID = testUserID
	dueEvent.OnDate = notifyAt.Add(30 * time.Minute)
	dueEvent.Duration = time.Minute
	dueEvent.NotificateBefore = 30 * time.Minute
	require.NoError(t, s.Add(ctx, *dueEvent))

	futureEvent := storage.NewEvent()
	futureEvent.UserID = testUserID
	futureEvent.OnDate = notifyAt.Add(2 * time.Hour)
	futureEvent.Duration = time.Minute
	futureEvent.NotificateBefore = 30 * time.Minute
	require.NoError(t, s.Add(ctx, *futureEvent))

	events, err := s.GetReadyToNotification(ctx, notifyAt)
	require.NoError(t, err)
	require.Len(t, events, 3)
	require.Equal(t, pastEvent.ID, events[0].ID)
	require.Equal(t, withoutNotificationBefore.ID, events[1].ID)
	require.Equal(t, dueEvent.ID, events[2].ID)
}

func TestUpdateNotified(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	notifiedAt := time.Date(2025, 1, 10, 12, 0, 0, 0, time.UTC)

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		s := New()
		event := storage.NewEvent()
		event.UserID = testUserID
		event.OnDate = notifiedAt.Add(-time.Hour)
		event.Duration = time.Minute
		event.NotificateBefore = 30 * time.Minute
		require.NoError(t, s.Add(ctx, *event))

		ready, err := s.GetReadyToNotification(ctx, notifiedAt)
		require.NoError(t, err)
		require.Len(t, ready, 1)

		updated, err := s.UpdateNotified(ctx, event.ID, notifiedAt)
		require.NoError(t, err)
		require.True(t, updated)

		found, err := s.GetByID(ctx, event.ID)
		require.NoError(t, err)
		require.NotNil(t, found.NotifiedAt)
		require.Equal(t, notifiedAt, *found.NotifiedAt)

		ready, err = s.GetReadyToNotification(ctx, notifiedAt)
		require.NoError(t, err)
		require.Empty(t, ready)
	})

	t.Run("not existing event", func(t *testing.T) {
		t.Parallel()

		s := New()

		updated, err := s.UpdateNotified(ctx, "missing-id", notifiedAt)
		require.False(t, updated)
		require.ErrorIs(t, err, storage.ErrNotFound)
	})

	t.Run("already notified event is not updated twice", func(t *testing.T) {
		t.Parallel()

		s := New()
		event := storage.NewEvent()
		event.UserID = testUserID
		event.OnDate = notifiedAt.Add(-time.Hour)
		event.Duration = time.Minute
		require.NoError(t, s.Add(ctx, *event))

		updated, err := s.UpdateNotified(ctx, event.ID, notifiedAt)
		require.NoError(t, err)
		require.True(t, updated)

		updated, err = s.UpdateNotified(ctx, event.ID, notifiedAt.Add(time.Hour))
		require.NoError(t, err)
		require.False(t, updated)

		found, err := s.GetByID(ctx, event.ID)
		require.NoError(t, err)
		require.NotNil(t, found.NotifiedAt)
		require.Equal(t, notifiedAt, *found.NotifiedAt)
	})

	t.Run("concurrent updates", func(t *testing.T) {
		t.Parallel()

		s := New()
		event := storage.NewEvent()
		event.UserID = testUserID
		event.OnDate = notifiedAt.Add(-time.Hour)
		event.Duration = time.Minute
		require.NoError(t, s.Add(ctx, *event))

		times := make([]time.Time, 10)
		var updatedCount atomic.Int64

		wg := sync.WaitGroup{}
		for i := range times {
			times[i] = notifiedAt.Add(time.Duration(i) * time.Minute)

			wg.Add(1)
			go func() {
				defer wg.Done()

				updated, err := s.UpdateNotified(ctx, event.ID, times[i])
				assert.NoError(t, err)
				if updated {
					updatedCount.Add(1)
				}

				_, _ = s.GetByID(ctx, event.ID)
			}()
		}
		wg.Wait()

		require.EqualValues(t, 1, updatedCount.Load())

		found, err := s.GetByID(ctx, event.ID)
		require.NoError(t, err)
		require.NotNil(t, found.NotifiedAt)
		require.Contains(t, times, *found.NotifiedAt)
	})
}

func TestUpdateSended(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	onDate := time.Date(2025, 1, 10, 12, 0, 0, 0, time.UTC)

	newEvent := func(s *Storage) *storage.Event {
		event := storage.NewEvent()
		event.UserID = testUserID
		event.OnDate = onDate
		event.Duration = time.Minute
		require.NoError(t, s.Add(ctx, *event))

		return event
	}

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		s := New()
		event := newEvent(s)

		updated, err := s.UpdateSended(ctx, event.ID)
		require.NoError(t, err)
		require.True(t, updated)

		found, err := s.GetByID(ctx, event.ID)
		require.NoError(t, err)
		require.True(t, found.IsSended)
	})

	t.Run("not existing event", func(t *testing.T) {
		t.Parallel()

		s := New()

		updated, err := s.UpdateSended(ctx, "missing-id")
		require.False(t, updated)
		require.ErrorIs(t, err, storage.ErrNotFound)
	})

	t.Run("already sent event is not updated twice", func(t *testing.T) {
		t.Parallel()

		s := New()
		event := newEvent(s)

		updated, err := s.UpdateSended(ctx, event.ID)
		require.NoError(t, err)
		require.True(t, updated)

		updated, err = s.UpdateSended(ctx, event.ID)
		require.NoError(t, err)
		require.False(t, updated)

		found, err := s.GetByID(ctx, event.ID)
		require.NoError(t, err)
		require.True(t, found.IsSended)
	})

	t.Run("concurrent updates", func(t *testing.T) {
		t.Parallel()

		s := New()
		event := newEvent(s)

		var updatedCount atomic.Int64

		wg := sync.WaitGroup{}
		for range 10 {
			wg.Add(1)
			go func() {
				defer wg.Done()

				updated, err := s.UpdateSended(ctx, event.ID)
				assert.NoError(t, err)
				if updated {
					updatedCount.Add(1)
				}

				_, _ = s.GetByID(ctx, event.ID)
			}()
		}
		wg.Wait()

		require.EqualValues(t, 1, updatedCount.Load())

		found, err := s.GetByID(ctx, event.ID)
		require.NoError(t, err)
		require.True(t, found.IsSended)
	})
}
