package updatewatch

import "time"

var beijing = time.FixedZone("Asia/Shanghai", 8*60*60)

// Due uses Beijing time independently of the host's configured timezone.
func Due(c Config, last, now time.Time) bool {
	_, due := scheduleWindow(c, last, now)
	return due
}

// A daily window starts at the configured time. Interval windows are anchored
// to the first automatic attempt, which is persisted separately from LastCheck.
func scheduleWindow(c Config, last, now time.Time) (time.Time, bool) {
	if c.DailyTime == "" {
		return time.Time{}, last.IsZero() || now.Sub(last) >= time.Duration(c.IntervalHours)*time.Hour
	}
	hm, err := time.Parse("15:04", c.DailyTime)
	if err != nil {
		return time.Time{}, false
	}
	local := now.In(beijing)
	slot := time.Date(local.Year(), local.Month(), local.Day(), hm.Hour(), hm.Minute(), 0, 0, beijing)
	return slot, !now.Before(slot) && last.Before(slot) && c.ScheduleChangedAt.Before(slot)
}

// BeginAttempt reserves one round. Save the state before making any requests.
func BeginAttempt(c Config, s *State, now time.Time, force bool) bool {
	if force {
		s.LastAttempt = now
		return true
	}
	window, due := scheduleWindow(c, s.LastCheck, now)
	if !due || (!s.LastAttempt.IsZero() && now.Sub(s.LastAttempt) < 30*time.Minute) {
		return false
	}
	if c.DailyTime == "" {
		window = s.RetryWindow
		if window.IsZero() || !now.Before(window.Add(time.Duration(c.IntervalHours)*time.Hour)) {
			window = now
		}
	}
	if !window.Equal(s.RetryWindow) {
		s.RetryWindow = window
		s.Attempts = 0
	}
	if s.Attempts >= 3 {
		return false
	}
	s.Attempts++
	s.LastAttempt = now
	return true
}
