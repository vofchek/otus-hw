-- +goose up
insert into calendar_user(id, name) 
values (1, 'first'), (2, 'second')
ON CONFLICT (id) DO NOTHING
;

-- +goose down
delete from calendar_user where id in (1,2);