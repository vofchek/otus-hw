-- +goose up
insert into calendar_user(id, name) 
values (1, 'first'), (2, 'second')
ON CONFLICT (id) DO NOTHING
;
