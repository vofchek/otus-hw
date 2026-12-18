package sqlstorage

import (
	"context"
	"errors"
	"fmt"
	"time"

	pgx "github.com/jackc/pgx/v5"
	"github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/storage"
)

type Storage struct {
	dsn         string
	conn        *pgx.Conn
	isConnected bool
}

func New(dsn string) *Storage {
	return &Storage{dsn: dsn}
}

func (s *Storage) Connect(ctx context.Context) error {
	conn, err := pgx.Connect(ctx, s.dsn)
	if err != nil {
		return err
	}

	if err := conn.Ping(ctx); err != nil {
		conn.Close(ctx)
		return err
	}

	s.conn = conn
	s.isConnected = true
	return nil
}

func (s *Storage) Close(ctx context.Context) error {
	if s.conn == nil {
		return nil
	}

	if err := s.conn.Close(ctx); err != nil {
		return err
	}

	s.conn = nil
	return nil
}

func (s *Storage) Add(ctx context.Context, event storage.Event) error {
	if err := s.assertEventValid(ctx, event); err != nil {
		return err
	}

	_, err := s.conn.Exec(
		ctx,
		`
			INSERT INTO calendar_event(
				id, title, on_date, duration, description, user_id, notificate_before, is_sended
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`,
		event.ID,
		event.Title,
		event.OnDate,
		event.Duration,
		event.Description,
		event.UserID,
		event.NotificateBefore,
		event.IsSended,
	)
	return err
}

func (s *Storage) Update(ctx context.Context, event storage.Event) error {
	if err := s.assertEventValid(ctx, event); err != nil {
		return err
	}

	if _, err := s.GetByID(ctx, event.ID); err != nil {
		return err
	}

	_, err := s.conn.Exec(
		ctx,
		`
			UPDATE calendar_event
			SET
				title = $2,
				on_date = $3,
				duration = $4,
				description = $5,
				user_id = $6,
				notificate_before = $7,
				notified_at = $8,
				is_sended = $9
			WHERE id = $1
		`,
		event.ID,
		event.Title,
		event.OnDate,
		event.Duration,
		event.Description,
		event.UserID,
		event.NotificateBefore,
		event.NotifiedAt,
		event.IsSended,
	)
	return err
}

func (s *Storage) Delete(ctx context.Context, id string) error {
	if _, err := s.GetByID(ctx, id); err != nil {
		return err
	}

	_, err := s.conn.Exec(ctx, "DELETE FROM calendar_event WHERE id = $1", id)
	return err
}

func (s *Storage) DeleteAll(ctx context.Context) error {
	_, err := s.conn.Exec(ctx, `DELETE FROM calendar_event`)
	return err
}

func (s *Storage) GetByID(ctx context.Context, id string) (*storage.Event, error) {
	rows, err := s.conn.Query(ctx, "SELECT * FROM calendar_event WHERE id = $1", id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, storage.ErrNotFound
		}
		return nil, err
	}
	// закрытие строк происходит в CollectRows
	// defer rows.Close()
	event, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[storage.Event])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, storage.ErrNotFound
		}

		return nil, err
	}

	return &event, nil
}

func (s *Storage) GetAll(ctx context.Context) ([]storage.Event, error) {
	rows, err := s.conn.Query(ctx, "SELECT * FROM calendar_event ORDER BY id ASC")
	if err != nil {
		return nil, err
	}
	// закрытие строк происходит в CollectRows
	// defer rows.Close()

	return pgx.CollectRows(rows, pgx.RowToStructByName[storage.Event])
}

// поиск событий по пересечению с переданным событием.
// пересечение срабатывает только в рамках одного пользователя.
func (s *Storage) GetIntersected(ctx context.Context, event storage.Event) (*storage.Event, error) {
	rows, err := s.conn.Query(
		ctx,
		`
			select *
			from calendar_event
			where
				user_id = $1 AND
				on_date < $2 AND
				on_date + duration > $3 AND
				id <> $4
		`,
		event.UserID,
		event.OnDate.Add(event.Duration),
		event.OnDate,
		event.ID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, storage.ErrNotFound
		}

		return nil, fmt.Errorf("cant  err: %w", err)
	}

	eventIntersected, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[storage.Event])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, storage.ErrNotFound
		}

		return nil, err
	}

	return &eventIntersected, nil
}

func (s *Storage) GetByPeriod(ctx context.Context, userID int, from, to time.Time) ([]storage.Event, error) {
	rows, err := s.conn.Query(ctx,
		`
			SELECT * 
			FROM calendar_event 
			WHERE 
				on_date >= $1 AND 
				on_date <= $2 AND
				user_id = $3
			ORDER BY on_date ASC
		`,
		from,
		to,
		userID,
	)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByName[storage.Event])
}

func (s *Storage) GetBeforeDate(ctx context.Context, date time.Time) ([]storage.Event, error) {
	rows, err := s.conn.Query(ctx,
		`
			SELECT * 
			FROM calendar_event 
			WHERE on_date <= $1				
			ORDER BY on_date ASC
		`,
		date,
	)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByName[storage.Event])
}

func (s *Storage) DeleteMany(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}

	_, err := s.conn.Exec(ctx, "DELETE FROM calendar_event WHERE id = ANY($1)", ids)

	return err
}

// GetReadyToNotification возвращает события, время уведомления о которых уже наступило.
// Время уведомления рассчитывается как on_date - notificate_before.
func (s *Storage) GetReadyToNotification(ctx context.Context, notifyAt time.Time) ([]storage.Event, error) {
	rows, err := s.conn.Query(ctx,
		`
			SELECT * 
			FROM calendar_event 
			WHERE 
				on_date - COALESCE(notificate_before, interval '0') <= $1 AND
				notified_at IS NULL
			ORDER BY on_date ASC
		`,
		notifyAt,
	)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByName[storage.Event])
}

// обновление даты уведомления пользователя о событии.
func (s *Storage) UpdateNotified(
	ctx context.Context,
	eventID string,
	notifiedAt time.Time,
) (updated bool, err error) {
	if _, err = s.GetByID(ctx, eventID); err != nil {
		return false, err
	}

	r, err := s.conn.Exec(
		ctx,
		`
			UPDATE calendar_event
			SET				
				notified_at = $2
			WHERE id = $1 AND notified_at IS NULL

		`,
		eventID,
		notifiedAt,
	)

	return r.RowsAffected() != 0, err
}

// обновление флага отправки события.
func (s *Storage) UpdateSended(ctx context.Context, eventID string) (updated bool, err error) {
	if _, err = s.GetByID(ctx, eventID); err != nil {
		return false, err
	}

	r, err := s.conn.Exec(
		ctx,
		`
			UPDATE calendar_event
			SET
				is_sended = true
			WHERE id = $1 AND is_sended = false
		`,
		eventID,
	)
	if err != nil {
		return false, err
	}

	return r.RowsAffected() != 0, nil
}

func (s *Storage) assertEventValid(ctx context.Context, event storage.Event) error {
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

	eIntersected, err := s.GetIntersected(ctx, event)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return err
	} else if err == nil {
		return fmt.Errorf(
			"err: %w, intersection with event: {ID: %s, OnDate: %s, Duration: %s}",
			storage.ErrDateBusy,
			eIntersected.ID,
			eIntersected.OnDate,
			eIntersected.Duration,
		)
	}

	return nil
}
