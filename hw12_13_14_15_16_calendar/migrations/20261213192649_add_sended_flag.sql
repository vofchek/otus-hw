-- +goose Up
alter table calendar_event
    add column is_sended boolean not null default false
;
comment ON column calendar_event.is_sended is 'флаг что sender отправил событие';

-- +goose Down
alter table calendar_event
    drop column is_sended
;
