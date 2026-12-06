# Vestnik (Вестник) - The Messenger

A background worker service for sending task notifications.

## What it does

- Polls PostgreSQL every 5 minutes for today's timeline entries ("today" per user's `profiles.timezone`, default `Asia/Kolkata`)
- Schedules notifications 5 minutes before each task starts
- Uses Asynq + Redis for reliable task queuing

## Environment Variables

| Variable | Required | Example |
|---|---|---|
| `DATABASE_URL` | yes | `postgres://rythmn:rythmn@postgres:5432/rythmn?sslmode=disable` |
| `REDIS_URL` | yes | `redis://redis:6379` |

The scheduler only reads Postgres. The schema is owned by `backend/db/migrations` and applied by the backend on start.

Neo4j is no longer used; `NEO4J_*` variables are ignored.

## Running locally

```bash
go run .
```

## Tests

```bash
CGO_ENABLED=0 go test ./...
```

Integration tests start a throwaway `postgres:16-alpine` container via the docker CLI (or use `TEST_DATABASE_URL`) and apply `backend/db/migrations/0001_init.sql`.

## Docker

```bash
docker build -t drabuburhan/vestnik:latest .
docker push drabuburhan/vestnik:latest
```

## Railway Deployment

1. Create a new service in Railway
2. Connect this repo/directory
3. Set the environment variables (reference Redis and Postgres from your other services)
