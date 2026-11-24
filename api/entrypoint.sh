#!/bin/sh
set -e

# Wait for the database to be ready
echo "==> Waiting for database to be ready..."
until ./ostrakon-api db ping; do
  echo "Database is unavailable - sleeping"
  sleep 2
done

./ostrakon-api migrate status

echo "==> Running database migrations..."
./ostrakon-api migrate up

echo "==> Starting application..."
exec ./ostrakon-api serve
