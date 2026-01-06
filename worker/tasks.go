package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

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
}

func NewTaskReminderTask(payload TaskReminderPayload) (*asynq.Task, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return asynq.NewTask(TypeTaskReminder, data), nil
}

type TaskHandler struct {
	// Will add FCM client here later
}

func NewTaskHandler() *TaskHandler {
	return &TaskHandler{}
}

func (h *TaskHandler) HandleTaskReminder(ctx context.Context, t *asynq.Task) error {
	var payload TaskReminderPayload
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		return fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	log.Printf("🔔 Sending reminder to user %s for task %s (%s) at %d minutes",
		payload.UserID, payload.EntryID, payload.HabitName, payload.StartMinutes)

	// TODO: Implement FCM notification here

	return nil
}
