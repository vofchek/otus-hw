#!/bin/sh
set -eu

# Создаём тестовую БД, если её ещё нет (postgres-контейнер создаёт только POSTGRES_DB).
if [ -n "${TEST_DB:-}" ] && [ -n "${TEST_DB_ADMIN_DSN:-}" ]; then
	if ! psql "$TEST_DB_ADMIN_DSN" -tAc "SELECT 1 FROM pg_database WHERE datname='${TEST_DB}'" | grep -q 1; then
		echo "creating database ${TEST_DB}..."
		psql "$TEST_DB_ADMIN_DSN" -v ON_ERROR_STOP=1 -c "CREATE DATABASE \"${TEST_DB}\""
	else
		echo "database ${TEST_DB} exists"
	fi
fi

echo "running migrations..."
goose up

# Чистим данные, чтобы каждый прогон интеграционных тестов начинался с чистого состояния.
if [ -n "${TEST_CALENDAR_DSN:-}" ]; then
	echo "cleaning test data..."
	psql "$TEST_CALENDAR_DSN" -v ON_ERROR_STOP=1 -c 'TRUNCATE calendar_event, calendar_user RESTART IDENTITY CASCADE'
fi

echo "running seeds..."
goose -dir ./seeds -no-versioning up

echo "running integration tests..."
exec "$@"