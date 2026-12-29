package updatewatch

import (
	"testing"
	"time"
)

func TestDailyBeijingSchedule(t *testing.T) {
	at := func(s string) time.Time {
		v, e := time.Parse(time.RFC3339, s)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	c := DefaultConfig()
	c.DailyTime = "09:00"
	c.ScheduleChangedAt = at("2026-10-20T23:00:00+08:00")
	last := at("2026-10-20T00:35:00+08:00")
	for _, tc := range []struct {
		now  string
		want bool
	}{
		{"2026-10-20T23:01:00+08:00", false},
		{"2026-10-21T00:59:59Z", false},
		{"2026-10-21T01:00:00Z", true},
		{"2026-10-21T12:00:00+08:00", true},
	} {
		if got := Due(c, last, at(tc.now)); got != tc.want {
			t.Fatalf("%s: %v", tc.now, got)
		}
	}
	if Due(c, at("2026-10-21T09:01:00+08:00"), at("2026-10-21T12:00:00+08:00")) {
		t.Fatal("duplicate daily run")
	}
	c.DailyTime = "25:00"
	if c.Validate() == nil {
		t.Fatal("invalid time accepted")
	}
	c.DailyTime = ""
	if Due(c, last, last.Add(23*time.Hour)) || !Due(c, last, last.Add(24*time.Hour)) {
		t.Fatal("interval compatibility")
	}
}

func TestAttemptBudgetSurvivesRestart(t *testing.T) {
	c := DefaultConfig()
	c.DailyTime = "09:00"
	now := time.Date(2026, 11, 3, 9, 0, 0, 0, time.FixedZone("Asia/Shanghai", 28800))
	s := State{Seen: map[string]Event{}, Initialized: map[string]bool{}}
	path := t.TempDir() + "/state.json"
	for i := 0; i < 3; i++ {
		if !BeginAttempt(c, &s, now.Add(time.Duration(i)*30*time.Minute), false) {
			t.Fatal("attempt denied", i)
		}
		if err := Save(path, s); err != nil {
			t.Fatal(err)
		}
		var err error
		s, err = LoadState(path)
		if err != nil {
			t.Fatal(err)
		}
	}
	if BeginAttempt(c, &s, now.Add(2*time.Hour), false) {
		t.Fatal("budget exceeded")
	}
	if !BeginAttempt(c, &s, now.Add(3*time.Hour), true) || s.Attempts != 3 {
		t.Fatal("manual changed budget")
	}
	if !BeginAttempt(c, &s, now.Add(24*time.Hour), false) || s.Attempts != 1 {
		t.Fatal("next day not reset")
	}
	c.DailyTime = ""
	s = State{}
	if !BeginAttempt(c, &s, now, false) || BeginAttempt(c, &s, now.Add(time.Minute), false) {
		t.Fatal("cooldown")
	}
	s.Attempts = 3
	if BeginAttempt(c, &s, now.Add(23*time.Hour), false) || !BeginAttempt(c, &s, now.Add(24*time.Hour), false) {
		t.Fatal("interval budget")
	}
}

func TestAttemptUpgradeAndCooldownBoundary(t *testing.T) {
	c := DefaultConfig()
	now := time.Date(2026, 11, 3, 1, 0, 0, 0, time.UTC)
	// Previous versions only recorded the last attempt.
	s := State{LastAttempt: now.Add(-29 * time.Minute)}
	if BeginAttempt(c, &s, now, false) || !s.RetryWindow.IsZero() || s.Attempts != 0 {
		t.Fatal("denied attempt opened a new period")
	}
	first := now.Add(time.Minute)
	if !BeginAttempt(c, &s, first, false) || !s.RetryWindow.Equal(first) || s.Attempts != 1 {
		t.Fatal("first automatic attempt was not reserved")
	}
	if !BeginAttempt(c, &s, first.Add(time.Minute), true) || s.Attempts != 1 || !s.RetryWindow.Equal(first) {
		t.Fatal("manual check modified the automatic quota")
	}
	if BeginAttempt(c, &s, first.Add(30*time.Minute), false) {
		t.Fatal("ignored the more recent manual attempt")
	}
	if !BeginAttempt(c, &s, first.Add(31*time.Minute), false) || s.Attempts != 2 {
		t.Fatal("cooldown did not end at 30 minutes")
	}
}
