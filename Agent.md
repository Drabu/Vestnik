# Schedular (Vestnik)

## Stack
- Go 1.24, pgx/v5 (Postgres), Asynq (Redis)
- Background worker for notifications

## Environment
- DATABASE_URL=postgres://...
- REDIS_URL=redis://...

## Commands
```bash
go run .
CGO_ENABLED=0 go test ./...  # needs docker or TEST_DATABASE_URL
```

## Docker
```bash
docker buildx build --platform linux/amd64,linux/arm64 -t drabuburhan/schedular:dev --push .
```
