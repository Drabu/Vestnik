package db

import (
	"context"
	"fmt"
	"os"
	"testing"

	"schedular/internal/pgtest"
	"schedular/models"
)

var testClient *Client

func TestMain(m *testing.M) {
	pool, cleanup, err := pgtest.Start(context.Background())
	if err != nil {
		fmt.Println("skipping db integration tests:", err)
		os.Exit(0)
	}
	testClient = &Client{Pool: pool}
	code := m.Run()
	cleanup()
	os.Exit(code)
}

func mustExec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := testClient.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func TestGetAllTimelinesForDate(t *testing.T) {
	ctx := context.Background()
	mustExec(t, `INSERT INTO "user"(id, name, email) VALUES ('a', 'A', 'a@t'), ('b', 'B', 'b@t')`)
	mustExec(t, `INSERT INTO profiles(user_id, timezone) VALUES ('a', 'Asia/Kolkata')`)
	mustExec(t, `INSERT INTO habits(id, title, category, icon) VALUES ('h1', 'Run', 'Health', 'run')`)
	mustExec(t, `INSERT INTO timelines(id, user_id, date) VALUES
		('ta', 'a', '2026-12-06'), ('tb', 'b', '2026-12-06'), ('ta-old', 'a', '2026-12-05')`)
	mustExec(t, `INSERT INTO events(timeline_id, id, habit_id, start_minutes, duration_minutes, points, completion_status, is_compound) VALUES
		('ta', 'e2', 'h1', 600, 30, 10, 'completed', true),
		('ta', 'e1', 'missing-habit', 540, 15, 0, 'none', false),
		('ta-old', 'e1', 'h1', 540, 15, 0, 'none', false)`)

	got, err := testClient.GetAllTimelinesForDate(ctx, "2026-12-06")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d timelines, want 2", len(got))
	}
	byUser := map[string]models.Timeline{}
	for _, tl := range got {
		byUser[tl.UserID] = tl
	}
	a, b := byUser["a"], byUser["b"]
	if a.UserTimezone != "Asia/Kolkata" || a.Date != "2026-12-06" || a.ID != "ta" {
		t.Errorf("timeline a = %+v", a)
	}
	if len(a.Entries) != 2 || a.Entries[0].ID != "e1" || a.Entries[1].ID != "e2" {
		t.Fatalf("entries a = %+v", a.Entries)
	}
	if a.Entries[0].Habit != nil || a.Entries[0].HabitID != "missing-habit" {
		t.Errorf("orphan entry = %+v", a.Entries[0])
	}
	e2 := a.Entries[1]
	if e2.HabitName() != "Run" || !e2.IsCompound || e2.CompletionStatus != models.StatusCompleted || e2.Points != 10 || e2.DurationMinutes != 30 {
		t.Errorf("entry e2 = %+v", e2)
	}
	if b.UserTimezone != "" || len(b.Entries) != 0 {
		t.Errorf("timeline b = %+v", b)
	}
}

func TestAlexaAndTimezoneLookups(t *testing.T) {
	ctx := context.Background()
	mustExec(t, `INSERT INTO "user"(id, name, email) VALUES ('alexa', 'X', 'x@t'), ('bare', 'Y', 'y@t')`)
	mustExec(t, `INSERT INTO profiles(user_id, timezone, alexa_access_code, alexa_reminder_access_token, alexa_reminder_api_endpoint)
		VALUES ('alexa', 'Europe/London', 'code-1', 'tok', 'https://api.eu.amazonalexa.com')`)

	if code, err := testClient.GetUserAlexaCode(ctx, "alexa"); err != nil || code != "code-1" {
		t.Errorf("alexa code = %q, %v", code, err)
	}
	if code, err := testClient.GetUserAlexaCode(ctx, "bare"); err != nil || code != "" {
		t.Errorf("bare code = %q, %v", code, err)
	}
	s, err := testClient.GetUserAlexaReminderSettings(ctx, "alexa")
	if err != nil || s.AccessToken != "tok" || s.RefreshToken != "" || s.ApiEndpoint != "https://api.eu.amazonalexa.com" {
		t.Errorf("settings = %+v, %v", s, err)
	}
	if s, err := testClient.GetUserAlexaReminderSettings(ctx, "bare"); err != nil || s.AccessToken != "" {
		t.Errorf("bare settings = %+v, %v", s, err)
	}
	if tz, _ := testClient.GetUserTimezone(ctx, "alexa"); tz != "Europe/London" {
		t.Errorf("tz = %s", tz)
	}
	if tz, _ := testClient.GetUserTimezone(ctx, "bare"); tz != "UTC" {
		t.Errorf("bare tz = %s", tz)
	}
}
