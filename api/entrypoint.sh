#!/bin/sh
set -e

# Wait for the database to be ready
echo "==> Waiting for database to be ready..."
until ./api db ping; do
  echo "Database is unavailable - sleeping"
  sleep 2
done

./api migrate status

echo "==> Running database migrations..."
./api migrate up

echo "==> Starting application..."
exec ./api serve
