package domain

import (
	"sort"
	"strings"
	"time"
)

// DrillRun is one submitted فرضية, as the dashboard needs it.
type DrillRun struct {
	Score                      *float64
	Passed                     *bool // as stored: against the scenario's own pass mark
	NoShow                     bool
	Response, Repair           *time.Duration
	Site, Contractor, Scenario string
	System                     string // المنظومة: the drill's, else its scenario's
}

// DrillGroup is the result of a group of runs (one site, contractor…).
type DrillGroup struct {
	Name                  string
	Runs, Passed, NoShows int
	AvgScore              float64        // -1 when no run counts
	PassRate              float64        // -1 when no run counts
	MedianResponse        *time.Duration // nil when nobody arrived
}

// DrillStats summarises submitted runs.
type DrillStats struct {
	DrillGroup
	NoShowRate                       float64 // -1 with no runs
	MedianRepair                     *time.Duration
	BySite, ByContractor, ByScenario []DrillGroup
	BySystem                         []DrillGroup
}

// SummarizeDrills totals runs for the dashboard; groups are sorted worst
// first (lowest pass rate, then most runs).
func SummarizeDrills(runs []DrillRun) DrillStats {
	var st DrillStats
	st.DrillGroup = groupDrills("", runs)
	st.NoShowRate = -1
	if len(runs) > 0 {
		st.NoShowRate = float64(st.NoShows) / float64(len(runs)) * 100
	}
	var repairs []time.Duration
	for _, r := range runs {
		if r.Repair != nil {
			repairs = append(repairs, *r.Repair)
		}
	}
	st.MedianRepair = medianDuration(repairs)
	st.BySite = groupDrillsBy(runs, func(r DrillRun) string { return r.Site })
	st.ByContractor = groupDrillsBy(runs, func(r DrillRun) string { return r.Contractor })
	st.ByScenario = groupDrillsBy(runs, func(r DrillRun) string { return r.Scenario })
	st.BySystem = groupDrillsBy(runs, func(r DrillRun) string { return r.System })
	return st
}

func groupDrillsBy(runs []DrillRun, key func(DrillRun) string) []DrillGroup {
	by := map[string][]DrillRun{}
	for _, r := range runs {
		k := key(r)
		if k == "" {
			k = "—"
		}
		by[k] = append(by[k], r)
	}
	out := make([]DrillGroup, 0, len(by))
	for k, rs := range by {
		out = append(out, groupDrills(k, rs))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PassRate != out[j].PassRate {
			return out[i].PassRate < out[j].PassRate
		}
		if out[i].Runs != out[j].Runs {
			return out[i].Runs > out[j].Runs
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func groupDrills(name string, runs []DrillRun) DrillGroup {
	g := DrillGroup{Name: name, Runs: len(runs), AvgScore: -1, PassRate: -1}
	var sum float64
	var scored int
	var resp []time.Duration
	for _, r := range runs {
		if r.NoShow {
			g.NoShows++
		}
		if r.Response != nil {
			resp = append(resp, *r.Response)
		}
		if r.Score == nil || *r.Score < 0 {
			continue
		}
		scored++
		sum += *r.Score
		if (r.Passed != nil && *r.Passed) || (r.Passed == nil && DrillPassed(*r.Score)) {
			g.Passed++
		}
	}
	if scored > 0 {
		g.AvgScore = sum / float64(scored)
		g.PassRate = float64(g.Passed) / float64(scored) * 100
	}
	g.MedianResponse = medianDuration(resp)
	return g
}

func medianDuration(ds []time.Duration) *time.Duration {
	if len(ds) == 0 {
		return nil
	}
	s := append([]time.Duration(nil), ds...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	m := s[len(s)/2]
	if len(s)%2 == 0 {
		m = (s[len(s)/2-1] + s[len(s)/2]) / 2
	}
	m = m.Truncate(time.Minute)
	return &m
}

// DrillFailure is a criterion that often fails, with its most common reason.
type DrillFailure struct {
	Label     string
	Fails     int
	Answered  int
	TopReason string
}

// CriterionResult is one answered criterion (label, result, reason).
type CriterionResult struct{ Label, Result, Reason string }

// TopDrillFailures lists the criteria that failed most (no-shows left out:
// they fail everything and would hide the real weak points).
func TopDrillFailures(rs []CriterionResult, n int) []DrillFailure {
	type acc struct {
		DrillFailure
		reasons map[string]int
	}
	by := map[string]*acc{}
	for _, r := range rs {
		if r.Reason == ReasonNoShow || r.Result == "" || r.Result == DrillNA {
			continue
		}
		a := by[r.Label]
		if a == nil {
			a = &acc{DrillFailure: DrillFailure{Label: r.Label}, reasons: map[string]int{}}
			by[r.Label] = a
		}
		a.Answered++
		if r.Result == DrillFail {
			a.Fails++
			a.reasons[r.Reason]++
		}
	}
	var out []DrillFailure
	for _, a := range by {
		if a.Fails == 0 {
			continue
		}
		best := ""
		for k, c := range a.reasons {
			if best == "" || c > a.reasons[best] || (c == a.reasons[best] && k < best) {
				best = k
			}
		}
		a.TopReason = best
		out = append(out, a.DrillFailure)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Fails != out[j].Fails {
			return out[i].Fails > out[j].Fails
		}
		return out[i].Label < out[j].Label
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// CriterionLine is one criterion typed in the scenario editor.
type CriterionLine struct{ Label, Expected string }

// MaxDrillCriteria caps a scenario's criteria.
const MaxDrillCriteria = 40

// ParseCriteriaLines reads the scenario editor's criteria box: one criterion
// per line, "المعيار | النتيجة المتوقعة" (the expected result is optional).
// Returns an Arabic message when the list is unusable.
func ParseCriteriaLines(text string) ([]CriterionLine, string) {
	var out []CriterionLine
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		label, expected, _ := strings.Cut(line, "|")
		label = strings.Join(strings.Fields(label), " ")
		expected = strings.Join(strings.Fields(expected), " ")
		if label == "" {
			continue
		}
		if len([]rune(label)) > 120 || len([]rune(expected)) > 400 {
			return nil, "المعيار حتى 120 حرفاً والنتيجة المتوقعة حتى 400 حرف"
		}
		if seen[label] {
			return nil, "يوجد معيار مكرر في القائمة"
		}
		seen[label] = true
		out = append(out, CriterionLine{label, expected})
	}
	switch {
	case len(out) == 0:
		return nil, "أضف معياراً واحداً على الأقل"
	case len(out) > MaxDrillCriteria:
		return nil, "الحد الأقصى 40 معياراً"
	}
	return out, ""
}

// CriteriaText is the editor box's text for existing criteria.
func CriteriaText(cs []CriterionLine) string {
	var b strings.Builder
	for _, c := range cs {
		b.WriteString(c.Label)
		if c.Expected != "" {
			b.WriteString(" | ")
			b.WriteString(c.Expected)
		}
		b.WriteString("\n")
	}
	return b.String()
}
