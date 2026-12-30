package db

import (
	"context"
	"time"

	"schedular/models"
)

const timelinesForDateSQL = `
SELECT t.id, t.user_id, COALESCE(p.timezone, ''), to_char(t.date, 'YYYY-MM-DD'), t.created_at, t.updated_at,
       e.id, e.habit_id, e.start_minutes, e.duration_minutes, e.points, e.completion_status::text, e.notes, e.is_compound, e.is_anytime,
       h.id, h.title, h.category, h.icon, h.description
FROM timelines t
LEFT JOIN profiles p ON p.user_id = t.user_id
LEFT JOIN events e ON e.timeline_id = t.id
LEFT JOIN habits h ON h.id = e.habit_id
WHERE t.date = $1::date
ORDER BY t.id, e.start_minutes, e.id`

// GetAllTimelinesForDate returns every user's timeline for date (YYYY-MM-DD) with its events and habits.
func (c *Client) GetAllTimelinesForDate(ctx context.Context, date string) ([]models.Timeline, error) {
	rows, err := c.Pool.Query(ctx, timelinesForDateSQL, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var timelines []models.Timeline
	for rows.Next() {
		var (
			tl                                   models.Timeline
			createdAt, updatedAt                 time.Time
			eID, eHabitID, eStatus, eNotes       *string
			eStart, eDuration, ePoints           *int32
			eCompound, eAnytime                  *bool
			hID, hTitle, hCategory, hIcon, hDesc *string
		)
		if err := rows.Scan(&tl.ID, &tl.UserID, &tl.UserTimezone, &tl.Date, &createdAt, &updatedAt,
			&eID, &eHabitID, &eStart, &eDuration, &ePoints, &eStatus, &eNotes, &eCompound, &eAnytime,
			&hID, &hTitle, &hCategory, &hIcon, &hDesc); err != nil {
			return nil, err
		}

		if n := len(timelines); n == 0 || timelines[n-1].ID != tl.ID {
			tl.CreatedAt = createdAt.UTC().Format(time.RFC3339)
			tl.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
			tl.Entries = []models.TimelineEntry{}
			timelines = append(timelines, tl)
		}
		if eID == nil {
			continue
		}

		entry := models.TimelineEntry{
			ID:               *eID,
			HabitID:          *eHabitID,
			StartMinutes:     int(*eStart),
			DurationMinutes:  int(*eDuration),
			Points:           int(*ePoints),
			CompletionStatus: models.CompletionStatus(*eStatus),
			Notes:            *eNotes,
			IsCompound:       *eCompound,
			IsAnytime:        *eAnytime,
		}
		if hID != nil {
			entry.Habit = &models.Habit{ID: *hID, Title: *hTitle, Category: *hCategory, Icon: *hIcon, Description: *hDesc}
		}
		last := &timelines[len(timelines)-1]
		last.Entries = append(last.Entries, entry)
	}
	return timelines, rows.Err()
}
