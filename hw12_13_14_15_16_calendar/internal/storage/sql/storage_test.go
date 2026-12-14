package sqlstorage

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/storage"
)

const (
	testUserID      = 1
	otherTestUserID = 2
)

func TestAdd(t *testing.T) {
	if _, exists := os.LookupEnv("TEST_CALENDAR_DSN"); !exists {
		t.Skip("no TEST_CALENDAR_DSN")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	var err error

	s := New(os.Getenv("TEST_CALENDAR_DSN"))
	require.NoError(t, s.Connect(ctx))
	defer s.Close(ctx)

	event := storage.NewEvent()
	event.UserID = testUserID
	event.OnDate = time.Now()
	event.Duration = time.Second * 30

	err = s.Add(ctx, *event)
	require.NoError(t, err)
	require.NotEmpty(t, event.ID, "event did not get id")

	foundEvent, err := s.GetByID(context.Background(), event.ID)
	require.NoError(t, err)

	event.OnDate = event.OnDate.UTC().Truncate(time.Microsecond)
	foundEvent.OnDate = foundEvent.OnDate.UTC().Truncate(time.Microsecond)

	require.EqualValues(t, event, foundEvent)

	event1 := storage.NewEvent()
	event1.UserID = testUserID
	require.ErrorIs(t, s.Add(context.Background(), *event1), storage.ErrOnDateRequired)

	require.NoError(t, s.DeleteAll(ctx))
}

func TestUpdate(t *testing.T) {
	if _, exists := os.LookupEnv("TEST_CALENDAR_DSN"); !exists {
		t.Skip("no TEST_CALENDAR_DSN")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	var err error

	s := New(os.Getenv("TEST_CALENDAR_DSN"))
	require.NoError(t, s.Connect(ctx))
	defer s.Close(ctx)

	event := storage.NewEvent()
	event.UserID = testUserID
	event.Title = "update A"
	event.OnDate = time.Now()
	event.Duration = time.Second * 30

	err = s.Add(context.Background(), *event)
	require.NoError(t, err)

	event.Title = "udpate B"

	err = s.Update(context.Background(), *event)
	require.NoError(t, err)

	foundEvent, err := s.GetByID(context.Background(), event.ID)

	event.OnDate = event.OnDate.UTC().Truncate(time.Microsecond)
	foundEvent.OnDate = foundEvent.OnDate.UTC().Truncate(time.Microsecond)

	require.NoError(t, err)
	require.EqualValues(t, event, foundEvent)

	require.NoError(t, s.DeleteAll(ctx))
}

func TestDelete(t *testing.T) {
	if _, exists := os.LookupEnv("TEST_CALENDAR_DSN"); !exists {
		t.Skip("no TEST_CALENDAR_DSN")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	var err error

	s := New(os.Getenv("TEST_CALENDAR_DSN"))
	require.NoError(t, s.Connect(ctx))
	defer s.Close(ctx)

	event := storage.NewEvent()
	event.UserID = testUserID
	event.OnDate = time.Now()
	event.Duration = time.Second * 30

	err = s.Add(ctx, *event)
	require.NoError(t, err)

	err = s.Delete(ctx, event.ID)
	require.NoError(t, err)

	_, err = s.GetByID(ctx, event.ID)
	require.ErrorIs(t, err, storage.ErrNotFound)

	require.NoError(t, s.DeleteAll(ctx))
}

func TestGetAll(t *testing.T) {
	if _, exists := os.LookupEnv("TEST_CALENDAR_DSN"); !exists {
		t.Skip("no TEST_CALENDAR_DSN")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	var err error

	s := New(os.Getenv("TEST_CALENDAR_DSN"))
	require.NoError(t, s.Connect(ctx))
	defer s.Close(ctx)

	expectedEvents := make(map[string]string)

	for i := range 10 {
		event := storage.NewEvent()
		event.UserID = testUserID
		event.OnDate = time.Now().Add(time.Hour * time.Duration(i))
		event.Duration = time.Minute * 30

		expectedEvents[event.ID] = event.ID

		err := s.Add(context.Background(), *event)
		require.NoError(t, err)
	}

	events, err := s.GetAll(context.Background())
	require.NoError(t, err)

	require.GreaterOrEqual(t, len(events), 10)

	// проверяем что в хранилище разные события, а не одно и тоже или не nil
	ids := make(map[string]string)
	for _, e := range events {
		_, exists := expectedEvents[e.ID]
		if exists {
			ids[e.ID] = e.ID
		}
	}

	require.Equal(t, len(expectedEvents), len(ids))

	require.NoError(t, s.DeleteAll(ctx))
}

func TestErrors(t *testing.T) {
	if _, exists := os.LookupEnv("TEST_CALENDAR_DSN"); !exists {
		t.Skip("no TEST_CALENDAR_DSN")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	var err error

	s := New(os.Getenv("TEST_CALENDAR_DSN"))
	require.NoError(t, s.Connect(ctx))
	defer s.Close(ctx)

	// пересечение событий для пользователя
	t.Run("Add method generate ErrDateBusy for user", func(t *testing.T) {
		e := storage.NewEvent()
		e.OnDate = time.Now().Add(time.Hour * -12)
		e.Duration = time.Hour * 24
		e.UserID = 1

		require.NoError(t, s.Add(ctx, *e))

		eNext := storage.NewEvent()
		eNext.OnDate = time.Now().Add(time.Hour * -3)
		eNext.Duration = time.Minute * 30
		eNext.UserID = 1

		err = s.Add(ctx, *eNext)
		require.NotEqual(t, e.ID, eNext.ID, "ids must be different")
		require.ErrorIs(t, err, storage.ErrDateBusy)
		require.NoError(t, s.DeleteAll(ctx))
	})

	t.Run("Update method generate ErrNotFound by not existing id", func(t *testing.T) {
		e := storage.NewEvent()
		e.OnDate = time.Now().Add(time.Hour * -12)
		e.Duration = time.Hour * 24
		e.UserID = 1

		err = s.Update(ctx, *e)
		require.ErrorIs(t, err, storage.ErrNotFound)
	})

	t.Run("Delete method generate ErrNotFound by not existing id", func(t *testing.T) {
		err = s.Delete(ctx, uuid.Must(uuid.NewV7()).String())
		require.ErrorIs(t, err, storage.ErrNotFound)
	})

	t.Run("Update method generate ErrDateBusy for user", func(t *testing.T) {
		e := storage.NewEvent()
		e.OnDate = time.Now().Add(time.Hour * -12)
		e.Duration = time.Hour * 24
		e.UserID = 1

		require.NoError(t, s.Add(ctx, *e))

		eNext := storage.NewEvent()
		// через 3 дня
		eNext.OnDate = time.Now().Add(time.Hour * 3 * 24)
		eNext.Duration = time.Minute * 30
		eNext.UserID = 1

		require.NoError(t, s.Add(ctx, *eNext))

		eNext.OnDate = time.Now()
		err = s.Update(ctx, *eNext)
		require.ErrorIs(t, err, storage.ErrDateBusy)

		require.NoError(t, s.DeleteAll(ctx))
	})

	t.Run("no ErrDateBusy for different users", func(t *testing.T) {
		e := storage.NewEvent()
		e.OnDate = time.Now().Add(time.Hour * -12)
		e.Duration = time.Hour * 24
		e.UserID = testUserID

		require.NoError(t, s.Add(ctx, *e))

		eNext := storage.NewEvent()
		eNext.OnDate = time.Now().Add(time.Hour * -3)
		eNext.Duration = time.Minute * 30
		eNext.UserID = otherTestUserID

		require.NotEqual(t, e.ID, eNext.ID, "ids must be different")
		require.NoError(t, s.Add(ctx, *eNext))
		require.NoError(t, s.DeleteAll(ctx))
	})

	t.Run("no ErrDateBusy for close dates", func(t *testing.T) {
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

		require.NoError(t, s.DeleteAll(ctx))
	})
}

func TestRequirements(t *testing.T) {
	if _, exists := os.LookupEnv("TEST_CALENDAR_DSN"); !exists {
		t.Skip("no TEST_CALENDAR_DSN")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	s := New(os.Getenv("TEST_CALENDAR_DSN"))
	require.NoError(t, s.Connect(ctx))
	defer s.Close(ctx)

	t.Run("require UserId", func(t *testing.T) {
		event := storage.NewEvent()

		err := s.Add(context.Background(), *event)
		require.ErrorIs(t, err, storage.ErrUserIDRequired)
	})

	t.Run("require OnDate", func(t *testing.T) {
		event := storage.NewEvent()

		err := s.Add(context.Background(), *event)
		require.ErrorIs(t, err, storage.ErrUserIDRequired)
	})

	t.Run("require Duration", func(t *testing.T) {
		event := storage.NewEvent()
		event.UserID = testUserID
		event.OnDate = time.Now()

		err := s.Add(context.Background(), *event)
		require.ErrorIs(t, err, storage.ErrDurationRequired)
	})
}

func TestGetByPeriod(t *testing.T) {
	if _, exists := os.LookupEnv("TEST_CALENDAR_DSN"); !exists {
		t.Skip("no TEST_CALENDAR_DSN")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	s := New(os.Getenv("TEST_CALENDAR_DSN"))
	require.NoError(t, s.Connect(ctx))
	defer s.Close(ctx)

	var err error

	event := storage.NewEvent()
	event.UserID = testUserID
	event.OnDate = time.Now()
	event.Duration = time.Second * 30

	err = s.Add(ctx, *event)
	require.NoError(t, err)
	require.NotEmpty(t, event.ID, "event did not get id")

	event1 := storage.NewEvent()
	event1.UserID = testUserID
	event1.OnDate = time.Now().Add(time.Hour * 12)
	event1.Duration = time.Second * 30

	err = s.Add(ctx, *event1)
	require.NoError(t, err)
	require.NotEmpty(t, event1.ID, "event did not get id")

	found, err := s.GetByPeriod(ctx, testUserID, time.Now(), time.Now().Add(time.Hour*2))
	require.NoError(t, err)
	for _, e := range found {
		require.Equal(t, event.ID, e.ID)
	}

	require.NoError(t, s.DeleteAll(ctx))
}

func TestGetBeforeDate(t *testing.T) {
	if _, exists := os.LookupEnv("TEST_CALENDAR_DSN"); !exists {
		t.Skip("no TEST_CALENDAR_DSN")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	s := New(os.Getenv("TEST_CALENDAR_DSN"))
	require.NoError(t, s.Connect(ctx))
	defer s.Close(ctx)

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

	require.NoError(t, s.DeleteAll(ctx))
}

func TestDeleteMany(t *testing.T) {
	if _, exists := os.LookupEnv("TEST_CALENDAR_DSN"); !exists {
		t.Skip("no TEST_CALENDAR_DSN")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	s := New(os.Getenv("TEST_CALENDAR_DSN"))
	require.NoError(t, s.Connect(ctx))
	defer s.Close(ctx)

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

	_, err = s.GetByID(ctx, event1.ID)
	require.ErrorIs(t, err, storage.ErrNotFound)

	_, err = s.GetByID(ctx, event3.ID)
	require.ErrorIs(t, err, storage.ErrNotFound)

	found, err := s.GetByID(ctx, event2.ID)
	require.NoError(t, err)
	require.Equal(t, event2.ID, found.ID)

	require.NoError(t, s.DeleteAll(ctx))
}

func TestGetReadyToNotification(t *testing.T) {
	if _, exists := os.LookupEnv("TEST_CALENDAR_DSN"); !exists {
		t.Skip("no TEST_CALENDAR_DSN")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	s := New(os.Getenv("TEST_CALENDAR_DSN"))
	require.NoError(t, s.Connect(ctx))
	defer s.Close(ctx)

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

	require.NoError(t, s.DeleteAll(ctx))
}

func TestUpdateNotified(t *testing.T) {
	if _, exists := os.LookupEnv("TEST_CALENDAR_DSN"); !exists {
		t.Skip("no TEST_CALENDAR_DSN")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	s := New(os.Getenv("TEST_CALENDAR_DSN"))
	require.NoError(t, s.Connect(ctx))
	defer s.Close(ctx)
	defer func() {
		require.NoError(t, s.DeleteAll(context.Background()))
	}()

	notifiedAt := time.Date(2025, 1, 10, 12, 0, 0, 0, time.UTC)
	truncate := func(v time.Time) time.Time {
		return v.UTC().Truncate(time.Microsecond)
	}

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
	require.Equal(t, truncate(notifiedAt), truncate(*found.NotifiedAt))

	ready, err = s.GetReadyToNotification(ctx, notifiedAt)
	require.NoError(t, err)
	require.Empty(t, ready)

	// повторный вызов не должен перезаписывать время уведомления
	updated, err = s.UpdateNotified(ctx, event.ID, notifiedAt.Add(time.Hour))
	require.NoError(t, err)
	require.False(t, updated)

	found, err = s.GetByID(ctx, event.ID)
	require.NoError(t, err)
	require.NotNil(t, found.NotifiedAt)
	require.Equal(t, truncate(notifiedAt), truncate(*found.NotifiedAt))

	updated, err = s.UpdateNotified(ctx, uuid.NewString(), notifiedAt)
	require.False(t, updated)
	require.ErrorIs(t, err, storage.ErrNotFound)
}

func TestUpdateSended(t *testing.T) {
	if _, exists := os.LookupEnv("TEST_CALENDAR_DSN"); !exists {
		t.Skip("no TEST_CALENDAR_DSN")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	s := New(os.Getenv("TEST_CALENDAR_DSN"))
	require.NoError(t, s.Connect(ctx))
	defer s.Close(ctx)
	defer func() {
		require.NoError(t, s.DeleteAll(context.Background()))
	}()

	event := storage.NewEvent()
	event.UserID = testUserID
	event.OnDate = time.Date(2025, 1, 10, 12, 0, 0, 0, time.UTC)
	event.Duration = time.Minute
	require.NoError(t, s.Add(ctx, *event))

	updated, err := s.UpdateSended(ctx, event.ID)
	require.NoError(t, err)
	require.True(t, updated)

	found, err := s.GetByID(ctx, event.ID)
	require.NoError(t, err)
	require.True(t, found.IsSended)

	// повторный вызов не должен менять уже установленный флаг
	updated, err = s.UpdateSended(ctx, event.ID)
	require.NoError(t, err)
	require.False(t, updated)

	found, err = s.GetByID(ctx, event.ID)
	require.NoError(t, err)
	require.True(t, found.IsSended)

	updated, err = s.UpdateSended(ctx, uuid.NewString())
	require.False(t, updated)
	require.ErrorIs(t, err, storage.ErrNotFound)
}
