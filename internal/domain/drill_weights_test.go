package domain

import (
	"math"
	"testing"
	"time"
)

func TestDrillScoreWeighted(t *testing.T) {
	w := func(res string, wt float64) WeightedAnswer { return WeightedAnswer{Result: res, Weight: wt} }
	for _, c := range []struct {
		name string
		in   []WeightedAnswer
		want float64
	}{
		{"weights decide", []WeightedAnswer{w("pass", 60), w("fail", 40)}, 60},
		{"partial is half", []WeightedAnswer{w("pass", 50), w("partial", 50)}, 75},
		{"n/a rescales", []WeightedAnswer{w("pass", 30), w("fail", 30), w("na", 40)}, 50},
		{"retired is left out", []WeightedAnswer{w("pass", 50), {Result: "fail", Weight: 50, Retired: true}}, 100},
		{"all retired keeps its own", []WeightedAnswer{{Result: "pass", Retired: true}, {Result: "fail", Retired: true}, w("na", 50)}, 50},
		{"unknown weighs the mean", []WeightedAnswer{w("pass", 20), w("pass", 40), w("fail", -1)}, 66.67},
		{"unanswered doesn't count", []WeightedAnswer{w("pass", 50), w("", 50)}, 100},
		{"equal weights = old score", []WeightedAnswer{w("pass", 1), w("pass", 1), w("fail", 1)}, 66.67},
	} {
		if got := DrillScoreWeighted(c.in); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if DrillScoreWeighted([]WeightedAnswer{w("na", 50)}) != -1 || DrillScoreWeighted(nil) != -1 {
		t.Error("nothing countable is -1")
	}
	if !DrillPassedAt(80, 80) || DrillPassedAt(79.99, 80) || !DrillPassedAt(70, 0) {
		t.Error("pass mark")
	}
}

func TestEvenWeights(t *testing.T) {
	for _, n := range []int{1, 3, 7, 12, 40} {
		ws := EvenWeights(n)
		var sum float64
		for _, x := range ws {
			sum += x
		}
		if len(ws) != n || math.Abs(sum-100) > 1e-9 {
			t.Errorf("%d: %v (sum %v)", n, ws, sum)
		}
	}
}

func TestValidateScenarioCriteria(t *testing.T) {
	ok := []CriterionInput{{Label: "تأمين الموقع", Weight: 40}, {Label: "إعادة الخدمة", Weight: 60}}
	if errs, total := ValidateScenarioCriteria(ok, 70); len(errs) != 0 || total != 100 {
		t.Fatalf("valid: %v %v", errs, total)
	}
	bad := []CriterionInput{{Label: "أ", Weight: 40}, {Label: "أ", Weight: 50}, {Label: " ", Weight: 5}}
	errs, total := ValidateScenarioCriteria(bad, 0)
	if errs["crit-1"] == "" || errs["crit-2"] == "" || errs["weights"] == "" || errs["pass_mark"] == "" || total != 95 {
		t.Fatalf("invalid: %v %v", errs, total)
	}
	if errs, _ := ValidateScenarioCriteria(nil, 70); errs["criteria"] == "" {
		t.Fatal("empty list")
	}
}

func TestValidateDrillPolicy(t *testing.T) {
	at := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	base := DrillSubmit{Reported: &at}
	for _, c := range []struct {
		name string
		a    DrillAnswer
		ok   bool
	}{
		{"pass", DrillAnswer{Result: "pass"}, true},
		{"partial needs a note", DrillAnswer{Result: "partial"}, false},
		{"partial with note", DrillAnswer{Result: "partial", Note: "بدون لوحة تحذير"}, true},
		{"fail needs a photo", DrillAnswer{Result: "fail", Reason: "late"}, false},
		{"fail with photo", DrillAnswer{Result: "fail", Reason: "late", HasPhoto: true}, true},
		{"other reason needs a note", DrillAnswer{Result: "fail", Reason: "other", HasPhoto: true}, false},
	} {
		in := base
		in.Answers = []DrillAnswer{c.a}
		if got := len(ValidateDrill(in)) == 0; got != c.ok {
			t.Errorf("%s: ok=%v", c.name, got)
		}
	}
	// A no-show needs nothing more than the report time.
	ns := DrillSubmit{Reported: &at, NoShow: true, Answers: []DrillAnswer{{Result: "fail", Reason: ReasonNoShow}}}
	if errs := ValidateDrill(ns); len(errs) != 0 {
		t.Errorf("no-show: %v", errs)
	}
}
