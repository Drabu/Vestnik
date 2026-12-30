package worker

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"schedular/db"
	"schedular/models"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
)

type TimelineReader interface {
	GetAllTimelinesForDate(ctx context.Context, date string) ([]models.Timeline, error)
}

type Enqueuer interface {
	Enqueue(task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error)
}

type Scheduler struct {
	client   Enqueuer
	closer   func() error
	timeline TimelineReader
	now      func() time.Time
}

// NewSchedulerWith builds a scheduler from explicit parts; used by tests.
func NewSchedulerWith(enq Enqueuer, reader TimelineReader, now func() time.Time) *Scheduler {
	return &Scheduler{client: enq, closer: func() error { return nil }, timeline: reader, now: now}
}

func NewScheduler(dbClient *db.Client) (*Scheduler, error) {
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
		client:   client,
		closer:   client.Close,
		timeline: dbClient,
		now:      time.Now,
	}, nil
}

func (s *Scheduler) Close() error {
	return s.closer()
}

// Evening nudge for unfinished anytime entries: 19:00 user-local, one 5-minute tick wide.
const (
	nudgeMinutes = 19 * 60
	nudgeWindow  = 5
)

func (s *Scheduler) ScheduleTaskReminders(ctx context.Context) error {
	nowUTC := s.now().UTC()

	// Get timelines for multiple dates to handle timezone differences
	// (e.g., it could be Jan 8 in IST but still Jan 7 in UTC)
	dates := []string{
		nowUTC.Add(-24 * time.Hour).Format("2006-01-02"), // yesterday UTC
		nowUTC.Format("2006-01-02"),                      // today UTC
		nowUTC.Add(24 * time.Hour).Format("2006-01-02"),  // tomorrow UTC
	}

	scheduledCount := 0
	for _, queryDate := range dates {
		timelines, err := s.timeline.GetAllTimelinesForDate(ctx, queryDate)
		if err != nil {
			log.Printf("Failed to get timelines for %s: %v", queryDate, err)
			continue
		}

		for _, timeline := range timelines {
			// Get user's timezone, default to Asia/Kolkata if not set
			defaultTz := "Asia/Kolkata"
			tzName := timeline.UserTimezone
			if tzName == "" {
				tzName = defaultTz
			}
			userLoc, err := time.LoadLocation(tzName)
			if err != nil {
				log.Printf("Invalid timezone %s for user %s, falling back to %s: %v", tzName, timeline.UserID, defaultTz, err)
				userLoc, _ = time.LoadLocation(defaultTz)
			}

			// Get current time in user's timezone
			userNow := nowUTC.In(userLoc)
			userToday := userNow.Format("2006-01-02")

			// Skip if timeline date doesn't match user's local date
			if timeline.Date != userToday {
				continue
			}

			currentMinutes := userNow.Hour()*60 + userNow.Minute()

			// Evening nudge: sent from the first tick in the 19:00 window so it sees live statuses.
			if currentMinutes >= nudgeMinutes && currentMinutes < nudgeMinutes+nudgeWindow {
				var todo []string
				for _, entry := range timeline.Entries {
					if entry.IsAnytime && entry.CompletionStatus == models.StatusNone {
						todo = append(todo, entry.HabitName())
					}
				}
				if len(todo) > 0 {
					payload := TaskReminderPayload{UserID: timeline.UserID, EntryID: "anytime:" + timeline.UserID, HabitName: strings.Join(todo, ", "), Anytime: true}
					if task, err := NewTaskReminderTask(payload, timeline.Date); err == nil {
						if _, err := s.client.Enqueue(task); err == nil {
							scheduledCount++
						} else if !errors.Is(err, asynq.ErrTaskIDConflict) && !errors.Is(err, asynq.ErrDuplicateTask) {
							log.Printf("Failed to enqueue anytime nudge for %s: %v", timeline.UserID, err)
						}
					}
				}
			}

			for _, entry := range timeline.Entries {
				if entry.CompletionStatus != models.StatusNone || entry.IsAnytime {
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

				task, err := NewTaskReminderTask(payload, timeline.Date)
				if err != nil {
					log.Printf("Failed to create task for entry %s: %v", entry.ID, err)
					continue
				}

				_, err = s.client.Enqueue(task, asynq.ProcessIn(delay))
				if err != nil {
					// Skip logging for duplicate task errors (expected behavior)
					if !errors.Is(err, asynq.ErrTaskIDConflict) && !errors.Is(err, asynq.ErrDuplicateTask) {
						log.Printf("Failed to enqueue task for entry %s: %v", entry.ID, err)
					}
					continue
				}

				scheduledCount++
				log.Printf("📅 Scheduled reminder for user %s, task %s in %v", timeline.UserID, entry.HabitName(), delay)
			}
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
