package models

type CompletionStatus string

const (
	StatusNone      CompletionStatus = "none"
	StatusOnTime    CompletionStatus = "onTime"
	StatusDelayed   CompletionStatus = "delayed"
	StatusPartial   CompletionStatus = "partial"
	StatusCompleted CompletionStatus = "completed"
	StatusMissed    CompletionStatus = "missed"
	StatusAvoided   CompletionStatus = "avoided"
)

type Habit struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Category    string `json:"category"`
	Icon        string `json:"icon,omitempty"`
	Description string `json:"description,omitempty"`
	CreatedAt   string `json:"createdAt,omitempty"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
}

type TimelineEntry struct {
	ID               string           `json:"id"`
	HabitID          string           `json:"habitId"`
	Habit            *Habit           `json:"habit,omitempty"`
	StartMinutes     int              `json:"startMinutes"`
	DurationMinutes  int              `json:"durationMinutes"`
	Points           int              `json:"points"`
	CompletionStatus CompletionStatus `json:"completionStatus"`
	Notes            string           `json:"notes,omitempty"`
	IsCompound       bool             `json:"isCompound"`
	IsAnytime        bool             `json:"isAnytime"`
	CreatedAt        string           `json:"createdAt,omitempty"`
	UpdatedAt        string           `json:"updatedAt,omitempty"`
}

func (e TimelineEntry) HabitName() string {
	if e.Habit != nil {
		return e.Habit.Title
	}
	return ""
}

type Timeline struct {
	ID           string          `json:"id"`
	UserID       string          `json:"userId"`
	UserTimezone string          `json:"userTimezone"` // IANA timezone e.g. "Asia/Kolkata"
	Date         string          `json:"date"`
	Entries      []TimelineEntry `json:"entries"`
	CreatedAt    string          `json:"createdAt"`
	UpdatedAt    string          `json:"updatedAt"`
}
