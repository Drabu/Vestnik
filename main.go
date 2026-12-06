package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"schedular/db"
	"schedular/worker"
)

func main() {
	log.Println("🔔 Schedular - Starting...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dbClient, err := db.NewClientFromEnv(ctx)
	if err != nil {
		log.Fatalf("Failed to create Postgres client: %v", err)
	}
	defer dbClient.Close()

	if err := dbClient.VerifyConnection(ctx); err != nil {
		log.Fatalf("Failed to connect to Postgres: %v", err)
	}
	log.Println("Connected to Postgres successfully")

	w, err := worker.NewWorker(dbClient)
	if err != nil {
		log.Fatalf("Failed to create worker: %v", err)
	}

	scheduler, err := worker.NewScheduler(dbClient)
	if err != nil {
		log.Fatalf("Failed to create scheduler: %v", err)
	}

	go func() {
		log.Println("Starting Asynq worker...")
		if err := w.Start(); err != nil {
			log.Fatalf("Worker error: %v", err)
		}
	}()

	go func() {
		log.Println("Starting task scheduler...")
		scheduler.StartPeriodicScheduling(context.Background())
	}()

	log.Println("🚀 Schedular is running!")

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down Schedular...")
	w.Stop()
	scheduler.Close()
	log.Println("Schedular stopped.")
}
