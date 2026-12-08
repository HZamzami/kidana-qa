package domain

import "time"

// AccountActive reports whether an account may sign in: it is switched on
// and its optional end date (a seasonal account's last day) is today or
// later. today is the local date at midnight.
func AccountActive(active bool, until *time.Time, today time.Time) bool {
	if !active {
		return false
	}
	// Compare calendar days: a date column comes back as UTC midnight while
	// today is Riyadh midnight.
	return until == nil || until.Format(time.DateOnly) >= today.Format(time.DateOnly)
}

// DrillsOnly reports whether a role sees only الفرضيات (the seasonal
// evaluator): every other part of the app is closed to it.
func DrillsOnly(role string) bool { return role == "drill_evaluator" }
