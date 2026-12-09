package domain

import (
	"regexp"
	"strings"
)

// A خطة فرضية is one row of the old drill sheet: a scenario to run at a
// place with a contractor, a target number of runs, and who owns it. Runs
// started from a plan count towards its target.

// MaxPlanTarget caps a plan's target runs.
const MaxPlanTarget = 100

// PlanInput is a plan as typed or imported.
type PlanInput struct {
	No, Target                              int
	DrillType, Sector, Department, Location string
	Consultant, ContractorOther             string
	HasScenario                             bool
}

// ValidatePlan returns Arabic messages by field.
func ValidatePlan(in PlanInput) map[string]string {
	errs := map[string]string{}
	if in.No < 1 || in.No > 999999 {
		errs["plan_no"] = "اكتب رقم الفرضية (رقم موجب)"
	}
	if !in.HasScenario {
		errs["scenario_id"] = "اختر نوع العطل"
	}
	if in.Target < 0 || in.Target > MaxPlanTarget {
		errs["target_runs"] = "العدد المستهدف من 0 إلى 100"
	}
	for k, v := range map[string]string{"drill_type": in.DrillType, "owner_sector": in.Sector, "owner_department": in.Department,
		"location": in.Location, "consultant": in.Consultant, "contractor_other": in.ContractorOther} {
		if len([]rune(v)) > 120 {
			errs[k] = "حتى 120 حرفاً"
		}
	}
	return errs
}

// PlanProgress is how far a plan (or a scenario's plans) is from its target.
type PlanProgress struct {
	Done, Target int
}

// Behind: fewer runs than the target.
func (p PlanProgress) Behind() bool { return p.Done < p.Target }

// Pct is done ÷ target × 100, capped at 100; -1 with no target.
func (p PlanProgress) Pct() float64 {
	if p.Target <= 0 {
		return -1
	}
	return min(100, float64(p.Done)/float64(p.Target)*100)
}

// SplitSiteLocation splits the sheet's الموقع «منى - قسم أ» into the site
// («منى») and the place within it («قسم أ»). Dashes of any kind count.
func SplitSiteLocation(s string) (site, location string) {
	s = strings.Join(strings.Fields(s), " ")
	for _, sep := range []string{" - ", " – ", " — ", "-", "–", "—"} {
		if a, b, ok := strings.Cut(s, sep); ok {
			return strings.TrimSpace(a), strings.TrimSpace(b)
		}
	}
	return s, ""
}

var bulletRe = regexp.MustCompile(`^\s*(?:[•●▪◦\-*–]|\d+[.)\-]|[٠-٩]+[.)\-])\s*`)

// ParseExpectedBullets reads the sheet's «النتيجة المتوقعة»: one criterion
// per line, «• الاسم: النتيجة». Lines without a colon are names alone.
// Repeated names are dropped; at most MaxDrillCriteria are kept.
func ParseExpectedBullets(text string) []CriterionLine {
	var out []CriterionLine
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		line = bulletRe.ReplaceAllString(line, "")
		label, expected, _ := strings.Cut(line, ":")
		label = clip(strings.Join(strings.Fields(label), " "), 120)
		expected = clip(strings.Join(strings.Fields(expected), " "), 400)
		if label == "" || seen[labelKey(label)] || len(out) == MaxDrillCriteria {
			continue
		}
		seen[labelKey(label)] = true
		out = append(out, CriterionLine{label, expected})
	}
	return out
}

// TestStep is one «الاختبار الأول: الاسم» paragraph of «طريقة اختبار الإجراءات».
type TestStep struct{ Name, Text string }

var stepRe = regexp.MustCompile(`^\s*الاختبار\s+[^:：]{1,20}[:：]\s*(.+)$`)

// ParseTestSteps splits «طريقة اختبار الإجراءات» into its steps: a heading
// line «الاختبار <الترتيب>: <الاسم>» and the lines under it. Text before
// the first step (the introduction) is dropped.
func ParseTestSteps(text string) []TestStep {
	var out []TestStep
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		if m := stepRe.FindStringSubmatch(line); m != nil {
			out = append(out, TestStep{Name: strings.Join(strings.Fields(m[1]), " ")})
			continue
		}
		if len(out) == 0 || strings.TrimSpace(line) == "" {
			continue
		}
		last := &out[len(out)-1]
		if last.Text != "" {
			last.Text += "\n"
		}
		last.Text += strings.TrimSpace(line)
	}
	for i := range out {
		out[i].Text = clip(out[i].Text, 2000)
	}
	return out
}

// MatchStep finds the test step that explains a criterion: the same name,
// or one name containing the other, or most of the words shared. "" when
// none fits.
func MatchStep(label string, steps []TestStep) string {
	lk := labelKey(label)
	best, bestScore := "", 0.0
	for _, st := range steps {
		if st.Text == "" {
			continue
		}
		sk := labelKey(stripParens(st.Name))
		switch {
		case sk == lk:
			return st.Text
		case strings.Contains(sk, lk) || strings.Contains(lk, sk):
			if bestScore < 0.9 {
				best, bestScore = st.Text, 0.9
			}
		default:
			if sc := wordOverlap(lk, sk); sc >= 0.6 && sc > bestScore {
				best, bestScore = st.Text, sc
			}
		}
	}
	return best
}

var parensRe = regexp.MustCompile(`\s*\([^)]*\)`)

func stripParens(s string) string { return parensRe.ReplaceAllString(s, "") }

// labelKey compares names loosely: no tatweel or diacritics, one form of
// alef, ta marbuta and ya, and «ال» dropped from each word.
func labelKey(s string) string {
	// أ إ آ → ا, ة → ه, ى → ي, tatweel dropped.
	r := strings.NewReplacer("\u0623", "\u0627", "\u0625", "\u0627", "\u0622", "\u0627", "\u0629", "\u0647", "\u0649", "\u064a", "\u0640", "")
	s = r.Replace(stripDiacritics(s))
	words := strings.Fields(s)
	for i, w := range words {
		if strings.HasPrefix(w, alPrefix) && len([]rune(w)) > 3 {
			words[i] = strings.TrimPrefix(w, alPrefix)
		}
	}
	return strings.Join(words, " ")
}

const alPrefix = "\u0627\u0644" // «ال»

func stripDiacritics(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 0x064B && r <= 0x0652 {
			return -1
		}
		return r
	}, s)
}

// wordOverlap is the share of the shorter name's words found in the other.
func wordOverlap(a, b string) float64 {
	wa, wb := strings.Fields(a), strings.Fields(b)
	if len(wa) == 0 || len(wb) == 0 {
		return 0
	}
	if len(wa) > len(wb) {
		wa, wb = wb, wa
	}
	set := map[string]bool{}
	for _, w := range wb {
		set[w] = true
	}
	n := 0
	for _, w := range wa {
		if set[w] {
			n++
		}
	}
	return float64(n) / float64(len(wa))
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// SameLabel reports whether two criterion names are the same loosely.
func SameLabel(a, b string) bool { return labelKey(a) == labelKey(b) }
