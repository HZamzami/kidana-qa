package domain

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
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
	DrillPass = "pass"
	DrillFail = "fail"
	DrillNA   = "na" // doesn't apply here
)

// «خارج عن إرادة المقاول» was dropped (2026-12): what isn't the contractor's
// to do is «لا ينطبق». Old answers were moved to na.
var DrillResultOrder = []string{DrillPass, DrillPartial, DrillFail, DrillNA}

// Standard reasons for a failed criterion (free text in the old system made
// them impossible to count).
const ReasonNoShow = "no_show"

var DrillReasonOrder = []string{ReasonNoShow, "not_started", "late", "no_tools", "no_ppe", "poor_work", "other"}

// DrillCount is how a فرضية's criteria came out.
type DrillCount struct{ Pass, Partial, Fail, NA, Open int }

// CountDrill tallies results ("" = not answered yet).
func CountDrill(results []string) DrillCount {
	var c DrillCount
	for _, r := range results {
		switch r {
		case DrillPass:
			c.Pass++
		case DrillPartial:
			c.Partial++
		case DrillFail:
			c.Fail++
		case DrillNA:
			c.NA++
		default:
			c.Open++
		}
	}
	return c
}

// DrillScore scores with equal weights: (pass + ½ partial) ÷ (pass + partial
// + fail) × 100, rounded to 2 decimals; criteria that don't apply are left
// out. -1 when nothing counts. Weighted runs use DrillScoreWeighted.
func DrillScore(results []string) float64 {
	ans := make([]WeightedAnswer, len(results))
	for i, r := range results {
		ans[i] = WeightedAnswer{Result: r, Weight: 1}
	}
	return DrillScoreWeighted(ans)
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
type DrillAnswer struct {
	Result, Reason, Note string
	HasPhoto             bool
}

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
		errs["reported_at"] = "سجّل وقت رفع البلاغ"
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
	// The evaluation policy (دليل سياسة التقييم): «تم جزئياً» says what was
	// missing; «لم يتم» has a reason (typed when «أخرى») and a photo.
	for _, a := range in.Answers {
		note := strings.TrimSpace(a.Note) != ""
		switch {
		case !slices.Contains(DrillResultOrder, a.Result):
			errs[""] = "أجب عن كل المعايير قبل الإرسال"
		case a.Result == DrillPartial && !note:
			errs[""] = "اكتب ملاحظة لكل معيار «تم جزئياً»: ما الذي نقص؟"
		case a.Result == DrillFail && !slices.Contains(DrillReasonOrder, a.Reason):
			errs[""] = "اختر سبب كل معيار لم يتم"
		case a.Result == DrillFail && a.Reason == OtherKey && !note:
			errs[""] = "اكتب السبب في الملاحظة لكل معيار سببه «أخرى»"
		case a.Result == DrillFail && !a.HasPhoto:
			errs[""] = "أرفق صورة لكل معيار «لم يتم»"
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

// DrillReopenWindow: an evaluator may reopen their own submitted فرضية this
// long after sending it (to correct a time); later only an admin can.
const DrillReopenWindow = 24 * time.Hour

// CanReopenDrill: admins always; the evaluator who ran it within the window.
func CanReopenDrill(admin, mine bool, submittedAt *time.Time, now time.Time) bool {
	if admin {
		return true
	}
	return mine && submittedAt != nil && now.Sub(*submittedAt) <= DrillReopenWindow
}

// ParseHHMM reads a duration typed as hours:minutes ("1:05", "0:45", "١:٠٥")
// or as plain minutes ("45"). ok is false for anything else or over 48 h.
func ParseHHMM(s string) (d time.Duration, ok bool) {
	s = strings.ReplaceAll(ASCIIDigits(s), "\u066b", ":") // Arabic decimal separator typed for ":"
	if s == "" {
		return 0, false
	}
	h, m := "0", s
	if a, b, found := strings.Cut(s, ":"); found {
		h, m = a, b
		if len(m) != 2 {
			return 0, false
		}
	}
	hn, err1 := strconv.Atoi(h)
	mn, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hn < 0 || mn < 0 || (strings.Contains(s, ":") && mn > 59) {
		return 0, false
	}
	d = time.Duration(hn)*time.Hour + time.Duration(mn)*time.Minute
	return d, d <= 48*time.Hour
}

// DrillClock is the time editor's input: the day and clock time the report
// was raised, and the two durations as typed (empty = not yet).
type DrillClock struct {
	Day              time.Time // the date, in Riyadh
	Clock            string    // "HH:MM"
	Response, Repair string
}

// ComposeDrillTimes turns the editor's input into the three moments.
// Errors are keyed by field, in Arabic.
func ComposeDrillTimes(in DrillClock, loc *time.Location) (reported, arrived, restored *time.Time, errs map[string]string) {
	errs = map[string]string{}
	c, err := time.ParseInLocation("15:04", ASCIIDigits(in.Clock), loc)
	if err != nil {
		errs["reported_clock"] = "اكتب وقت رفع البلاغ (ساعة:دقيقة)"
		return nil, nil, nil, errs
	}
	y, mo, d := in.Day.Date()
	r := time.Date(y, mo, d, c.Hour(), c.Minute(), 0, 0, loc)
	reported = &r
	if strings.TrimSpace(in.Response) == "" {
		if strings.TrimSpace(in.Repair) != "" {
			errs["response"] = "اكتب زمن الاستجابة أولاً"
		}
		return reported, nil, nil, errs
	}
	resp, ok := ParseHHMM(in.Response)
	if !ok {
		errs["response"] = "اكتب المدة ساعات:دقائق، مثل 0:25"
		return reported, nil, nil, errs
	}
	a := r.Add(resp)
	arrived = &a
	if strings.TrimSpace(in.Repair) == "" {
		return reported, arrived, nil, errs
	}
	rep, ok := ParseHHMM(in.Repair)
	if !ok {
		errs["repair"] = "اكتب المدة ساعات:دقائق، مثل 1:10"
		return reported, arrived, nil, errs
	}
	b := a.Add(rep)
	return reported, arrived, &b, errs
}

// ExtractTagNumber reads an asset tag number from a scanned QR or barcode:
// short text is the number itself; for a link, the last path segment or the
// value of a common id parameter. "" when nothing usable.
func ExtractTagNumber(raw string) string {
	s := strings.TrimSpace(ASCIIDigits(raw))
	if s == "" {
		return ""
	}
	if u, err := url.Parse(s); err == nil && u.Scheme != "" && u.Host != "" {
		q := u.Query()
		for _, k := range []string{"asset", "assetnum", "tag", "id", "code"} {
			if v := strings.TrimSpace(q.Get(k)); v != "" {
				return clipTag(v)
			}
		}
		parts := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' })
		if len(parts) == 0 {
			return ""
		}
		return clipTag(parts[len(parts)-1])
	}
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	return clipTag(s)
}

func clipTag(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 40 {
		s = string(r[:40])
	}
	return s
}
