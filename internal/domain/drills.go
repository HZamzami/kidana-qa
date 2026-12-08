package domain

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// الفرضيات: unannounced drills that test a contractor's response to a staged
// fault. Practice followed: ISO 22301 §8.5 (exercises with objective
// evaluation criteria) and HSEEP-style evaluation guides (each criterion met
// or not, with the reason), with response, repair and restore times taken from
// the clock as in EN 15341 maintenance KPIs. Drills never touch inspection
// scores or acceptance; they are the fifth part of the contractor score.

// DrillPassMark: a فرضية passes at 70% (the mark the old system used).
const DrillPassMark = 70.0

// MinDrillsForScore: fewer فرضيات than this in a period and the part is left
// out of the contractor score (the other parts are scaled up).
const MinDrillsForScore = 3

// Drill criterion results.
const (
	DrillPass     = "pass"
	DrillFail     = "fail"
	DrillNA       = "na"       // doesn't apply here
	DrillExternal = "external" // outside the contractor's control (e.g. the power company)
)

var DrillResultOrder = []string{DrillPass, DrillFail, DrillNA, DrillExternal}

// Standard reasons for a failed criterion (free text in the old system made
// them impossible to count).
const ReasonNoShow = "no_show"

var DrillReasonOrder = []string{ReasonNoShow, "not_started", "late", "no_tools", "no_ppe", "poor_work", "other"}

// DrillCount is how a فرضية's criteria came out.
type DrillCount struct{ Pass, Fail, NA, External, Open int }

// CountDrill tallies results ("" = not answered yet).
func CountDrill(results []string) DrillCount {
	var c DrillCount
	for _, r := range results {
		switch r {
		case DrillPass:
			c.Pass++
		case DrillFail:
			c.Fail++
		case DrillNA:
			c.NA++
		case DrillExternal:
			c.External++
		default:
			c.Open++
		}
	}
	return c
}

// DrillScore is pass ÷ (pass + fail) × 100, rounded to 2 decimals; criteria
// that don't apply or were outside the contractor's control are left out.
// -1 when nothing counts.
func DrillScore(results []string) float64 {
	c := CountDrill(results)
	if c.Pass+c.Fail == 0 {
		return -1
	}
	return math.Round(float64(c.Pass)/float64(c.Pass+c.Fail)*10000) / 100
}

// DrillPassed reports whether a score passes.
func DrillPassed(score float64) bool { return score >= DrillPassMark }

// DrillTimes are the measured durations; nil when a pair is missing.
type DrillTimes struct {
	Response *time.Duration // told → arrived
	Repair   *time.Duration // arrived → service back
	Total    *time.Duration // told → service back
}

// MeasureDrill computes the durations from the three clock times.
func MeasureDrill(reported, arrived, restored *time.Time) DrillTimes {
	span := func(a, b *time.Time) *time.Duration {
		if a == nil || b == nil || b.Before(*a) {
			return nil
		}
		d := b.Sub(*a).Truncate(time.Minute)
		return &d
	}
	return DrillTimes{Response: span(reported, arrived), Repair: span(arrived, restored), Total: span(reported, restored)}
}

// FmtMinutes shows a duration as h:mm ("0:12", "1:05").
func FmtMinutes(d time.Duration) string {
	m := int(d.Minutes())
	return fmt.Sprintf("%d:%02d", m/60, m%60)
}

// DrillAnswer is one criterion as submitted.
type DrillAnswer struct{ Result, Reason string }

// DrillSubmit is what submitting a فرضية checks.
type DrillSubmit struct {
	Answers                     []DrillAnswer
	Reported, Arrived, Restored *time.Time
	NoShow                      bool
}

// ValidateDrill returns field → Arabic message ("" key for the whole form).
// A no-show needs only the time the contractor was told.
func ValidateDrill(in DrillSubmit) map[string]string {
	errs := map[string]string{}
	if in.Reported == nil {
		errs["reported_at"] = "سجّل وقت إبلاغ المقاول"
	}
	if in.NoShow {
		return errs
	}
	if in.Arrived != nil && in.Reported != nil && in.Arrived.Before(*in.Reported) {
		errs["arrived_at"] = "وقت الوصول قبل وقت البلاغ"
	}
	if in.Restored != nil && in.Arrived != nil && in.Restored.Before(*in.Arrived) {
		errs["restored_at"] = "وقت عودة الخدمة قبل وقت الوصول"
	}
	for _, a := range in.Answers {
		switch {
		case !slices.Contains(DrillResultOrder, a.Result):
			errs[""] = "أجب عن كل المعايير قبل الإرسال"
		case a.Result == DrillFail && !slices.Contains(DrillReasonOrder, a.Reason):
			errs[""] = "اختر سبب كل معيار لم يتم"
		}
	}
	return errs
}

// DrillParties: the bodies that took part, offered as chips ("other" is typed).
var DrillPartyOrder = []string{"إدارة مركز مالك", "إدارة المرافق", "إدارة الأمن والسلامة", "الاستشاري"}

// CleanParties trims, drops blanks and repeats, and caps the list.
func CleanParties(in []string) []string {
	out := []string{}
	for _, p := range in {
		p = strings.Join(strings.Fields(p), " ")
		if p == "" || slices.Contains(out, p) || len([]rune(p)) > 80 {
			continue
		}
		out = append(out, p)
		if len(out) == 8 {
			break
		}
	}
	return out
}
