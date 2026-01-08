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

	neo4jClient, err := db.NewNeo4jClient()
	if err != nil {
		log.Fatalf("Failed to create Neo4j client: %v", err)
	}
	defer neo4jClient.Close(context.Background())

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := neo4jClient.VerifyConnection(ctx); err != nil {
		log.Fatalf("Failed to connect to Neo4j: %v", err)
	}
	log.Println("Connected to Neo4j successfully")

	w, err := worker.NewWorker(neo4jClient)
	if err != nil {
		log.Fatalf("Failed to create worker: %v", err)
	}

	scheduler, err := worker.NewScheduler(neo4jClient)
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
