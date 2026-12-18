#!/bin/sh
set -eu

echo "running migrations..."
make migrate-up

echo "starting calendar-api..."
exec "$BIN_FILE" -config "$CONFIG_FILE"