package domain

import (
	"math"
	"strconv"
	"strings"
)

// Weighted فرضية scoring (2026-12, the user's choice): each معيار has a
// weight (the scenario's weights add up to 100) and each scenario its own
// pass mark. «تم» earns the full weight, «تم جزئياً» half, «لم يتم» none;
// «لا ينطبق» and criteria an admin retired are left out and the rest
// rescaled (a run with nothing else left keeps its own at equal weights). Changing weights or the pass mark recalculates past فرضيات.

// DrillPartial: done in part (needs a note saying what was missing).
const DrillPartial = "partial"

// WeightedAnswer is one criterion's result with its current weight. Weight
// < 0 means the criterion is unknown (an old run whose criterion is gone);
// Retired means an admin retired it. Both are handled by DrillScoreWeighted.
type WeightedAnswer struct {
	Result  string
	Weight  float64
	Retired bool
}

func credit(result string) (float64, bool) {
	switch result {
	case DrillPass:
		return 1, true
	case DrillPartial:
		return 0.5, true
	case DrillFail:
		return 0, true
	}
	return 0, false // na, unanswered
}

// DrillScoreWeighted is Σ weight × credit ÷ Σ weight × 100 over the criteria
// that count, rounded to 2 decimals; -1 when nothing counts. An unknown
// criterion weighs the mean of the known ones (equal share when none is known).
func DrillScoreWeighted(ans []WeightedAnswer) float64 {
	var known, nKnown float64
	for _, a := range ans {
		if a.Weight >= 0 && !a.Retired {
			known += a.Weight
			nKnown++
		}
	}
	fallback := 1.0
	if nKnown > 0 && known > 0 {
		fallback = known / nKnown
	}
	var got, total float64
	for _, a := range ans {
		if a.Retired {
			continue
		}
		c, counts := credit(a.Result)
		if !counts {
			continue
		}
		w := a.Weight
		if w < 0 {
			w = fallback
		}
		got += w * c
		total += w
	}
	if total == 0 {
		return retiredOnly(ans)
	}
	return math.Round(got/total*10000) / 100
}

// retiredOnly scores a run whose countable criteria were all retired since:
// it keeps its own criteria at equal weights rather than losing its score.
func retiredOnly(ans []WeightedAnswer) float64 {
	var got, total float64
	for _, a := range ans {
		if c, counts := credit(a.Result); counts && a.Retired {
			got += c
			total++
		}
	}
	if total == 0 {
		return -1
	}
	return math.Round(got/total*10000) / 100
}

// DrillPassedAt reports whether a score reaches a scenario's pass mark.
func DrillPassedAt(score, passMark float64) bool {
	if passMark <= 0 {
		passMark = DrillPassMark
	}
	return score >= passMark
}

// EvenWeights splits 100 across n criteria (2 decimals; the last takes the
// rounding remainder so the sum is exactly 100).
func EvenWeights(n int) []float64 {
	if n <= 0 {
		return nil
	}
	out := make([]float64, n)
	each := math.Floor(10000/float64(n)) / 100
	for i := range out {
		out[i] = each
	}
	out[n-1] = math.Round((100-each*float64(n-1))*100) / 100
	return out
}

// CriterionInput is one معيار card in the scenario editor.
type CriterionInput struct {
	ID                        int64 // 0 for a new one
	Label, Expected, Guidance string
	Weight                    float64
	WeightText                string // as typed, to report what was wrong
}

// WeightTolerance: the weights may be off 100 by rounding only.
const WeightTolerance = 0.05

// ValidateScenarioCriteria checks the editor's criteria and pass mark.
// Errors: "criteria" (the list), "crit-<i>" (one card), "pass_mark".
// Messages are Arabic; "%v" in "weights" is the current total.
func ValidateScenarioCriteria(cs []CriterionInput, passMark float64) (errs map[string]string, total float64) {
	errs = map[string]string{}
	if passMark < 1 || passMark > 100 {
		errs["pass_mark"] = "حد النجاح من 1 إلى 100"
	}
	switch {
	case len(cs) == 0:
		errs["criteria"] = "أضف معياراً واحداً على الأقل"
		return errs, 0
	case len(cs) > MaxDrillCriteria:
		errs["criteria"] = "الحد الأقصى 40 معياراً"
	}
	seen := map[string]bool{}
	for i, c := range cs {
		key := "crit-" + itoa(i)
		label := strings.TrimSpace(c.Label)
		switch {
		case label == "":
			errs[key] = "اكتب اسم المعيار"
		case len([]rune(label)) > 120 || len([]rune(c.Expected)) > 400 || len([]rune(c.Guidance)) > 2000:
			errs[key] = "المعيار حتى 120 حرفاً، والنتيجة المتوقعة حتى 400، والإرشاد حتى 2000"
		case seen[label]:
			errs[key] = "معيار مكرر"
		case c.Weight < 0 || c.Weight > 100 || math.IsNaN(c.Weight):
			errs[key] = "الوزن من 0 إلى 100"
		}
		seen[label] = true
		total += c.Weight
	}
	total = math.Round(total*100) / 100
	if _, bad := errs["criteria"]; !bad && math.Abs(total-100) > WeightTolerance {
		errs["weights"] = "مجموع الأوزان يجب أن يكون 100%"
	}
	return errs, total
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// Fmt2 formats a weight with at most two decimals ("8.33", "40", "12.5").
func Fmt2(v float64) string {
	s := strconv.FormatFloat(math.Round(v*100)/100, 'f', 2, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-" {
		return "0"
	}
	return s
}

// PctW is a weight or pass mark as an isolated "8.33%" for running text.
func PctW(v float64) string { return "\u2066" + Fmt2(v) + "%\u2069" }
