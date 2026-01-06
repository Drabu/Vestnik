# Vestnik (Вестник) - The Messenger

A background worker service for sending task notifications.

## What it does

- Polls Neo4j every 5 minutes for today's timeline entries
- Schedules notifications 5 minutes before each task starts
- Uses Asynq + Redis for reliable task queuing

## Environment Variables

```
REDIS_URL=redis://...
NEO4J_URI=bolt://...
NEO4J_USERNAME=neo4j
NEO4J_PASSWORD=...
```

## Running locally

```bash
go run .
```

## Docker

```bash
docker build -t drabuburhan/vestnik:latest .
docker push drabuburhan/vestnik:latest
```

## Railway Deployment

1. Create a new service in Railway
2. Connect this repo/directory
3. Set the environment variables (reference Redis and Neo4j from your other services)
