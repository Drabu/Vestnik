package worker

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"vestnik/db"
	"vestnik/models"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
)

type Scheduler struct {
	client      *asynq.Client
	neo4jClient *db.Neo4jClient
}

func NewScheduler(neo4jClient *db.Neo4jClient) (*Scheduler, error) {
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

	client := asynq.NewClient(redisOpt)

	return &Scheduler{
		client:      client,
		neo4jClient: neo4jClient,
	}, nil
}

func (s *Scheduler) Close() error {
	return s.client.Close()
}

func (s *Scheduler) ScheduleTaskReminders(ctx context.Context) error {
	now := time.Now()
	today := now.Format("2006-01-02")
	currentMinutes := now.Hour()*60 + now.Minute()

	timelines, err := s.neo4jClient.GetAllTimelinesForDate(ctx, today)
	if err != nil {
		return fmt.Errorf("failed to get timelines: %w", err)
	}

	scheduledCount := 0
	for _, timeline := range timelines {
		for _, entry := range timeline.Entries {
			if entry.CompletionStatus != models.StatusNone {
				continue
			}

			reminderMinutes := entry.StartMinutes - 5
			if reminderMinutes <= currentMinutes {
				continue
			}

			delay := time.Duration(reminderMinutes-currentMinutes) * time.Minute

			payload := TaskReminderPayload{
				UserID:       timeline.UserID,
				EntryID:      entry.ID,
				HabitName:    entry.HabitName(),
				StartMinutes: entry.StartMinutes,
			}

			task, err := NewTaskReminderTask(payload)
			if err != nil {
				log.Printf("Failed to create task for entry %s: %v", entry.ID, err)
				continue
			}

			_, err = s.client.Enqueue(task, asynq.ProcessIn(delay))
			if err != nil {
				log.Printf("Failed to enqueue task for entry %s: %v", entry.ID, err)
				continue
			}

			scheduledCount++
			log.Printf("📅 Scheduled reminder for user %s, task %s in %v", timeline.UserID, entry.HabitName(), delay)
		}
	}

	if scheduledCount > 0 {
		log.Printf("✅ Scheduled %d reminders", scheduledCount)
	}

	return nil
}

func (s *Scheduler) StartPeriodicScheduling(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	if err := s.ScheduleTaskReminders(ctx); err != nil {
		log.Printf("Error scheduling reminders: %v", err)
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.ScheduleTaskReminders(ctx); err != nil {
				log.Printf("Error scheduling reminders: %v", err)
			}
		}
	}
}
