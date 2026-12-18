-- +goose Up
alter table calendar_event
    add column notified_at timestamptz
;
comment ON column calendar_event.notified_at is 'дата и время уведомления';

-- +goose Down
alter table calendar_event
    drop column notified_at
;
