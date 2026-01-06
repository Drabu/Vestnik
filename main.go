package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"vestnik/db"
	"vestnik/worker"
)

func main() {
	log.Println("🔔 Vestnik - The Messenger - Starting...")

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

	w, err := worker.NewWorker()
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

	log.Println("🚀 Vestnik is running!")

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down Vestnik...")
	w.Stop()
	scheduler.Close()
	log.Println("Vestnik stopped. До свидания!")
}
