package domain

import (
	"slices"
	"strings"
	"time"
)

// Safety incident reports: near misses and lost-time accidents (LTA). An LTA
// is any accident that cost work time, with or without an injury; the injured
// person's details are asked only when someone was hurt. A report may stand
// alone or be linked to a work order.
//
// The form follows recognised practice so the records compare with other
// organisations:
//   - ISO 45001 §10.2: report, act (corrective actions) and close. Root-cause
//     investigation of an LTA belongs to HSE's own system.
//   - OSHA 29 CFR 1904.7: a lost-time (days-away) case counts calendar days
//     away from work, capped at 180.
//   - ESAW / ILO coding: the event (what happened), the nature of the injury
//     and the part of the body, each from a short fixed list.
//
// Reports are optional and no-blame: they never change an inspection score or
// a work order's acceptance. Corrective actions are findings.

const (
	IncidentNearMiss = "near_miss"
	IncidentLTA      = "lta"

	// MaxDaysLost is the OSHA cap on counted days away from work.
	MaxDaysLost = 180
)

// IncidentInput is what the report form submits, already trimmed.
type IncidentInput struct {
	Kind              string
	OccurredAt        *time.Time
	EventType         string
	Description       string
	PotentialSeverity string // near miss
	Likelihood        string // near miss
	HasInjury         string // LTA: "yes" | "no"
	PersonName        string // LTA with an injury
	Employer          string // LTA
	InjuryType        string // LTA
	BodyPart          string // LTA
	Treatment         string // LTA
	DaysLost          *int   // LTA, optional at first
	WorkStopped       string // "yes" | "no"
	Factors           []string
	SiteID            int64  // checked by the form
	SystemID          *int64 // optional
	ContractorID      *int64 // optional: a registered contractor…
	ContractorName    string // …or the name of one not in the system
}

// ValidateIncident checks a report. It returns field → Arabic message; the
// handler translates. Only what an inspector can know on the day is required.
func ValidateIncident(in IncidentInput, now time.Time) map[string]string {
	errs := map[string]string{}
	need := func(field, val, msg string) {
		if strings.TrimSpace(val) == "" {
			errs[field] = msg
		}
	}
	oneOf := func(field, val string, order []string, msg string) {
		if val == "" || !slices.Contains(order, val) {
			errs[field] = msg
		}
	}
	oneOf("kind", in.Kind, IncidentKindOrder, "اختر نوع البلاغ")
	switch {
	case in.OccurredAt == nil:
		errs["occurred_at"] = "حدّد تاريخ ووقت الحادث"
	case in.OccurredAt.After(now.Add(10 * time.Minute)):
		errs["occurred_at"] = "تاريخ الحادث لا يمكن أن يكون في المستقبل"
	}
	oneOf("event_type", in.EventType, IncidentEventOrder, "اختر ماذا حدث")
	need("description", in.Description, "اكتب وصفاً مختصراً لما حدث")
	if in.WorkStopped != "yes" && in.WorkStopped != "no" {
		errs["work_stopped"] = "حدّد هل أُوقف العمل"
	}
	for _, f := range in.Factors {
		if !slices.Contains(IncidentFactorOrder, f) {
			errs["factors"] = "اختيار غير معروف في العوامل المساهمة"
			break
		}
	}
	switch in.Kind {
	case IncidentNearMiss:
		oneOf("potential_severity", in.PotentialSeverity, PotentialSeverityOrder, "اختر أسوأ نتيجة كان يمكن أن تحدث")
		oneOf("likelihood", in.Likelihood, LikelihoodOrder, "اختر احتمال تكراره")
	case IncidentLTA:
		if in.HasInjury != "yes" && in.HasInjury != "no" {
			errs["has_injury"] = "حدّد هل نتجت عنه إصابة"
		}
		if msg := daysLostError(in.DaysLost); msg != "" {
			errs["days_lost"] = msg
		}
		if in.HasInjury != "yes" {
			break
		}
		need("person_name", in.PersonName, "اكتب اسم المصاب")
		oneOf("employer", in.Employer, EmployerOrder, "اختر جهة عمل المصاب")
		oneOf("injury_type", in.InjuryType, InjuryOrder, "اختر نوع الإصابة")
		oneOf("body_part", in.BodyPart, BodyPartOrder, "اختر موضع الإصابة")
		oneOf("treatment", in.Treatment, TreatmentOrder, "اختر نوع العلاج")
	}
	return errs
}

func daysLostError(d *int) string {
	if d != nil && (*d < 0 || *d > MaxDaysLost) {
		return "أيام الغياب بين 0 و180"
	}
	return ""
}

// IncidentRisk rates a near miss on a 3×3 matrix of the worst likely outcome
// and the likelihood of it happening again: low, medium or high. It returns ""
// when either input is missing.
func IncidentRisk(severity, likelihood string) string {
	s := slices.Index(PotentialSeverityOrder, severity) + 1
	l := slices.Index(LikelihoodOrder, likelihood) + 1
	if s == 0 || l == 0 {
		return ""
	}
	switch score := s * l; {
	case score >= 6:
		return "high"
	case score >= 3:
		return "medium"
	default:
		return "low"
	}
}

// ValidateIncidentClose: closing a report needs a short closing note (what
// was done, what was learnt), and for an LTA with an injury the days off
// (0 is allowed when the person came back the next shift). Investigating an
// LTA is HSE's job in their own system; corrective actions here are findings.
func ValidateIncidentClose(kind string, injured bool, note string, daysLost *int) map[string]string {
	errs := map[string]string{}
	if strings.TrimSpace(note) == "" {
		errs["closure_note"] = "اكتب ما تم قبل الإغلاق"
	}
	if kind == IncidentLTA && !injured {
		if msg := daysLostError(daysLost); msg != "" {
			errs["days_lost"] = msg
		}
	}
	if kind == IncidentLTA && injured {
		if daysLost == nil {
			errs["days_lost"] = "أدخل أيام الغياب قبل الإغلاق"
		} else if msg := daysLostError(daysLost); msg != "" {
			errs["days_lost"] = msg
		}
	}
	return errs
}

// IncidentDeletable: a report filed by mistake can be deleted while it is
// still open, by the person who filed it or an admin.
func IncidentDeletable(status string, reporter, user int64, admin bool) bool {
	return status == "open" && (admin || (reporter != 0 && reporter == user))
}

// DaysSince returns whole days from last to now, or -1 when there is no last
// (the zero time or a placeholder before year 2000).
func DaysSince(last, now time.Time) int {
	if last.IsZero() || last.Year() < 2000 {
		return -1
	}
	d := int(now.Sub(last).Hours() / 24)
	if d < 0 {
		return 0
	}
	return d
}

// SafetySummary holds the safety counts for the dashboard and reports.
type SafetySummary struct {
	LTA          int
	NearMiss     int
	OpenHighRisk int
	DaysLost     int
	DaysSinceLTA int // -1 when there has never been one
}
