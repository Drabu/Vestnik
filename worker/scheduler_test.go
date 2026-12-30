package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"schedular/db"
	"schedular/internal/pgtest"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"
)

var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	pool, cleanup, err := pgtest.Start(context.Background())
	if err != nil {
		fmt.Println("skipping worker integration tests:", err)
		os.Exit(0)
	}
	testPool = pool
	code := m.Run()
	cleanup()
	os.Exit(code)
}

type enqueued struct {
	task  *asynq.Task
	delay time.Duration
}

type fakeEnqueuer struct{ got []enqueued }

func (f *fakeEnqueuer) Enqueue(task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error) {
	e := enqueued{task: task}
	for _, o := range opts {
		if o.Type() == asynq.ProcessInOpt {
			e.delay = o.Value().(time.Duration)
		}
	}
	// The TaskID option lives inside the task, so dedupe on payload like Redis would on the ID.
	for _, prev := range f.got {
		if string(prev.task.Payload()) == string(task.Payload()) {
			return nil, asynq.ErrTaskIDConflict
		}
	}
	f.got = append(f.got, e)
	return &asynq.TaskInfo{}, nil
}

func mustExec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := testPool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func seedUser(t *testing.T, id, tz string) {
	t.Helper()
	mustExec(t, `INSERT INTO "user"(id, name, email) VALUES ($1, $1, $1 || '@test.local')`, id)
	if tz != "" {
		mustExec(t, `INSERT INTO profiles(user_id, timezone) VALUES ($1, $2)`, id, tz)
	}
}

func seedEvent(t *testing.T, userID, date, eventID, habitID string, start int, status string) {
	t.Helper()
	tlID := userID + "_" + date
	mustExec(t, `INSERT INTO timelines(id, user_id, date) VALUES ($1, $2, $3::date) ON CONFLICT DO NOTHING`, tlID, userID, date)
	mustExec(t, `INSERT INTO events(timeline_id, id, habit_id, start_minutes, duration_minutes, completion_status)
		VALUES ($1, $2, $3, $4, 30, $5::completion_status)`, tlID, eventID, habitID, start, status)
}

func TestScheduleRemindersTwoTimezones(t *testing.T) {
	ctx := context.Background()
	mustExec(t, `INSERT INTO habits(id, title) VALUES ('h-run', 'Run'), ('h-read', 'Read')`)

	// 02:00Z = 07:30 Dec 6 in Kolkata, 21:00 Dec 5 in New York.
	now := time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC)

	seedUser(t, "u-ist", "Asia/Kolkata")
	seedEvent(t, "u-ist", "2026-12-06", "e-0900", "h-run", 9*60, "none")
	seedEvent(t, "u-ist", "2026-12-06", "e-done", "h-run", 10*60, "completed")
	seedEvent(t, "u-ist", "2026-12-06", "e-past", "h-run", 7*60+30, "none")
	seedEvent(t, "u-ist", "2026-12-05", "e-yesterday", "h-run", 23*60, "none")

	seedUser(t, "u-nyc", "America/New_York")
	seedEvent(t, "u-nyc", "2026-12-05", "e-2200", "h-read", 22*60, "none")
	seedEvent(t, "u-nyc", "2026-12-06", "e-tomorrow", "h-read", 9*60, "none")

	dbClient := &db.Client{Pool: testPool}
	enq := &fakeEnqueuer{}
	s := NewSchedulerWith(enq, dbClient, func() time.Time { return now })
	if err := s.ScheduleTaskReminders(ctx); err != nil {
		t.Fatal(err)
	}

	want := map[string]struct {
		loc       string
		localTime string
		habit     string
	}{
		"e-0900": {"Asia/Kolkata", "2026-12-06 08:55", "Run"},
		"e-2200": {"America/New_York", "2026-12-05 21:55", "Read"},
	}
	if len(enq.got) != len(want) {
		t.Fatalf("enqueued %d tasks, want %d: %+v", len(enq.got), len(want), enq.got)
	}
	for _, e := range enq.got {
		if e.task.Type() != TypeTaskReminder {
			t.Errorf("task type = %s", e.task.Type())
		}
		var p TaskReminderPayload
		if err := json.Unmarshal(e.task.Payload(), &p); err != nil {
			t.Fatal(err)
		}
		w, ok := want[p.EntryID]
		if !ok {
			t.Errorf("unexpected reminder for %s", p.EntryID)
			continue
		}
		loc, _ := time.LoadLocation(w.loc)
		if got := now.Add(e.delay).In(loc).Format("2006-01-02 15:04"); got != w.localTime {
			t.Errorf("%s fires at %s local, want %s", p.EntryID, got, w.localTime)
		}
		if p.HabitName != w.habit {
			t.Errorf("%s habit = %q, want %q", p.EntryID, p.HabitName, w.habit)
		}
	}

	// A second run must not enqueue duplicates.
	if err := s.ScheduleTaskReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(enq.got) != len(want) {
		t.Fatalf("after rerun enqueued %d tasks, want %d", len(enq.got), len(want))
	}
}

func TestScheduleRemindersDefaultsToKolkataWithoutProfile(t *testing.T) {
	ctx := context.Background()
	mustExec(t, `INSERT INTO habits(id, title) VALUES ('h-med', 'Meditate')`)
	// 2027-01-10 03:00Z = 08:30 local Kolkata.
	now := time.Date(2027, 1, 10, 3, 0, 0, 0, time.UTC)
	seedUser(t, "u-noprofile", "")
	seedEvent(t, "u-noprofile", "2027-01-10", "e-0900", "h-med", 9*60, "none")

	enq := &fakeEnqueuer{}
	s := NewSchedulerWith(enq, &db.Client{Pool: testPool}, func() time.Time { return now })
	if err := s.ScheduleTaskReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(enq.got) != 1 {
		t.Fatalf("enqueued %d tasks, want 1", len(enq.got))
	}
	if enq.got[0].delay != 25*time.Minute {
		t.Errorf("delay = %v, want 25m", enq.got[0].delay)
	}
}

func TestAnytimeEntriesGetEveningNudgeOnly(t *testing.T) {
	ctx := context.Background()
	mustExec(t, `INSERT INTO habits(id, title) VALUES ('h-tax', 'File Taxes'), ('h-bank', 'Call Bank'), ('h-gym', 'Gym')`)
	seedUser(t, "u-any", "Asia/Kolkata")
	seedEvent(t, "u-any", "2026-12-07", "e-tax", "h-tax", 0, "none")
	seedEvent(t, "u-any", "2026-12-07", "e-bank", "h-bank", 0, "completed")
	seedEvent(t, "u-any", "2026-12-07", "e-gym", "h-gym", 21*60, "none")
	mustExec(t, `UPDATE events SET is_anytime = true, duration_minutes = 0 WHERE id IN ('e-tax', 'e-bank')`)

	payloads := func(now time.Time) []TaskReminderPayload {
		enq := &fakeEnqueuer{}
		s := NewSchedulerWith(enq, &db.Client{Pool: testPool}, func() time.Time { return now })
		if err := s.ScheduleTaskReminders(ctx); err != nil {
			t.Fatal(err)
		}
		var out []TaskReminderPayload
		for _, e := range enq.got {
			var p TaskReminderPayload
			_ = json.Unmarshal(e.task.Payload(), &p)
			if p.UserID == "u-any" {
				out = append(out, p)
			}
		}
		return out
	}

	// 08:00 IST: only the timed Gym reminder, no 00:00 reminder for anytime entries.
	got := payloads(time.Date(2026, 12, 7, 2, 30, 0, 0, time.UTC))
	if len(got) != 1 || got[0].EntryID != "e-gym" {
		t.Fatalf("morning: %+v", got)
	}

	// 19:02 IST: one nudge naming only the unfinished anytime entry.
	got = payloads(time.Date(2026, 12, 7, 13, 32, 0, 0, time.UTC))
	var nudges []TaskReminderPayload
	for _, p := range got {
		if p.Anytime {
			nudges = append(nudges, p)
		}
	}
	if len(nudges) != 1 || nudges[0].HabitName != "File Taxes" {
		t.Fatalf("evening nudge: %+v", got)
	}
}
