package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"schedular/db"

	"github.com/hibiken/asynq"
)

const (
	TypeTaskReminder = "task:reminder"
)

type TaskReminderPayload struct {
	UserID       string `json:"userId"`
	EntryID      string `json:"entryId"`
	HabitName    string `json:"habitName"`
	StartMinutes int    `json:"startMinutes"`
	// Anytime marks the evening nudge; HabitName then lists every unfinished anytime entry.
	Anytime bool `json:"anytime,omitempty"`
}

func NewTaskReminderTask(payload TaskReminderPayload, date string) (*asynq.Task, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	// Use unique task ID based on entry ID and date to prevent duplicates
	// Retain task info for 24 hours so the same task can't be re-added after processing
	// MaxRetry 0 - don't retry notifications (would cause duplicates)
	taskID := fmt.Sprintf("reminder:%s:%s", date, payload.EntryID)
	return asynq.NewTask(
		TypeTaskReminder,
		data,
		asynq.TaskID(taskID),
		asynq.Retention(24*time.Hour),
		asynq.MaxRetry(0),
	), nil
}

type TaskHandler struct {
	alexaNotifier        *AlexaNotifier
	alexaReminderService *AlexaReminderService
	dbClient             *db.Client
}

func NewTaskHandler(dbClient *db.Client) *TaskHandler {
	return &TaskHandler{
		alexaNotifier:        NewAlexaNotifier(),
		alexaReminderService: NewAlexaReminderService(),
		dbClient:             dbClient,
	}
}

func (h *TaskHandler) HandleTaskReminder(ctx context.Context, t *asynq.Task) error {
	var payload TaskReminderPayload
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		return fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	alexaCode, err := h.dbClient.GetUserAlexaCode(ctx, payload.UserID)
	if err != nil {
		log.Printf("Failed to get Alexa code for user %s: %v", payload.UserID, err)
		return fmt.Errorf("failed to get Alexa code: %w", err)
	}

	if alexaCode == "" {
		log.Printf("User %s has no Alexa access code configured, skipping notification", payload.UserID)
		return nil
	}

	message := fmt.Sprintf("Reminder: %s starts in 5 minutes", payload.HabitName)
	if payload.Anytime {
		message = "Still to do today: " + payload.HabitName
	}

	log.Printf("🔔 Sending Alexa reminder for %s to user %s", payload.HabitName, payload.UserID)

	if err := h.alexaNotifier.SendNotification(alexaCode, message); err != nil {
		log.Printf("Failed to send Alexa notification: %v", err)
		return err
	}

	log.Printf("✅ Sent Alexa notification for %s", payload.HabitName)

	// Also create an Alexa Reminder for the actual habit start time
	if !payload.Anytime {
		h.createAlexaReminder(ctx, payload)
	}

	return nil
}

// createAlexaReminder attempts to create a native Alexa reminder for the habit start time
func (h *TaskHandler) createAlexaReminder(ctx context.Context, payload TaskReminderPayload) {
	settings, err := h.dbClient.GetUserAlexaReminderSettings(ctx, payload.UserID)
	if err != nil {
		log.Printf("Failed to get Alexa reminder settings for user %s: %v", payload.UserID, err)
		return
	}

	if settings.AccessToken == "" {
		log.Printf("User %s has no Alexa Reminder access token configured, skipping reminder creation", payload.UserID)
		return
	}

	timezone, err := h.dbClient.GetUserTimezone(ctx, payload.UserID)
	if err != nil {
		log.Printf("Failed to get timezone for user %s, using UTC: %v", payload.UserID, err)
		timezone = "UTC"
	}

	// Calculate the actual start time (current notification is 5 min before)
	// StartMinutes is minutes from midnight
	now := time.Now()
	startTime := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	startTime = startTime.Add(time.Duration(payload.StartMinutes) * time.Minute)
	scheduledTime := startTime.Format("2006-01-02T15:04:00")

	apiEndpoint := settings.ApiEndpoint
	if apiEndpoint == "" {
		apiEndpoint = "https://api.amazonalexa.com"
	}

	message := fmt.Sprintf("Time to start: %s", payload.HabitName)

	resp, err := h.alexaReminderService.CreateReminder(apiEndpoint, settings.AccessToken, scheduledTime, timezone, message)
	if err != nil {
		log.Printf("Failed to create Alexa reminder for user %s: %v", payload.UserID, err)
		return
	}

	log.Printf("✅ Created Alexa reminder for %s (alertToken: %s)", payload.HabitName, resp.AlertToken)
}
