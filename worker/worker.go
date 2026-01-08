package worker

import (
	"fmt"
	"log"
	"os"

	"schedular/db"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
)

type Worker struct {
	server  *asynq.Server
	mux     *asynq.ServeMux
	handler *TaskHandler
}

func NewWorker(neo4jClient *db.Neo4jClient) (*Worker, error) {
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		return nil, fmt.Errorf("REDIS_URL environment variable not set")
	}

	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse REDIS_URL: %w", err)
	}

	redisOpt := asynq.RedisClientOpt{
		Addr:     opt.Addr,
		Password: opt.Password,
		DB:       opt.DB,
	}

	server := asynq.NewServer(
		redisOpt,
		asynq.Config{
			Concurrency: 10,
			Queues: map[string]int{
				"critical": 6,
				"default":  3,
				"low":      1,
			},
		},
	)

	handler := NewTaskHandler(neo4jClient)
	mux := asynq.NewServeMux()
	mux.HandleFunc(TypeTaskReminder, handler.HandleTaskReminder)

	return &Worker{
		server:  server,
		mux:     mux,
		handler: handler,
	}, nil
}

func (w *Worker) Start() error {
	log.Println("Asynq worker listening for tasks...")
	return w.server.Start(w.mux)
}

func (w *Worker) Stop() {
	w.server.Shutdown()
}
