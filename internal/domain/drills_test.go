package domain

import (
	"testing"
	"time"
)

func TestDrillScore(t *testing.T) {
	r := func(p, f, na int) []string {
		var out []string
		for range p {
			out = append(out, DrillPass)
		}
		for range f {
			out = append(out, DrillFail)
		}
		for range na {
			out = append(out, DrillNA)
		}
		return out
	}
	for _, tt := range []struct {
		name string
		in   []string
		want float64
		pass bool
	}{
		{"8 of 11 with one n/a (old system's 72.73%)", r(8, 3, 1), 72.73, true},
		{"all pass", r(12, 0, 0), 100, true},
		{"n/a is left out", r(7, 3, 2), 70, true},
		{"2 of 3", r(2, 1, 0), 66.67, false},
		{"no-show", r(0, 12, 0), 0, false},
	} {
		got := DrillScore(tt.in)
		if got != tt.want || DrillPassed(got) != tt.pass {
			t.Errorf("%s: %v (pass %v)", tt.name, got, DrillPassed(got))
		}
	}
	if DrillScore(r(0, 0, 3)) != -1 {
		t.Error("nothing countable")
	}
}

func TestMeasureDrill(t *testing.T) {
	at := func(h, m int) *time.Time { x := time.Date(2026, 6, 1, h, m, 30, 0, time.UTC); return &x }
	m := MeasureDrill(at(9, 0), at(9, 12), at(9, 42))
	if *m.Response != 12*time.Minute || *m.Repair != 30*time.Minute || *m.Total != 42*time.Minute {
		t.Fatalf("times = %v %v %v", *m.Response, *m.Repair, *m.Total)
	}
	if FmtMinutes(*m.Total) != "0:42" || FmtMinutes(65*time.Minute) != "1:05" {
		t.Fatal("format h:mm")
	}
	if m := MeasureDrill(at(9, 0), nil, at(9, 30)); m.Response != nil || m.Repair != nil || *m.Total != 30*time.Minute {
		t.Fatal("missing arrival")
	}
	if MeasureDrill(at(9, 30), at(9, 0), nil).Response != nil {
		t.Fatal("arrival before the call is no time")
	}
}

func TestValidateDrill(t *testing.T) {
	now := time.Now()
	later := now.Add(10 * time.Minute)
	ok := DrillSubmit{Reported: &now, Arrived: &later, Answers: []DrillAnswer{{Result: DrillPass}, {Result: DrillFail, Reason: "no_tools", HasPhoto: true}}}
	if e := ValidateDrill(ok); len(e) != 0 {
		t.Fatalf("valid: %v", e)
	}
	bad := ok
	bad.Answers = []DrillAnswer{{Result: DrillFail, HasPhoto: true}}
	if e := ValidateDrill(bad); e[""] == "" {
		t.Fatal("a fail needs a reason")
	}
	bad = ok
	bad.Answers = []DrillAnswer{{}}
	if e := ValidateDrill(bad); e[""] == "" {
		t.Fatal("every criterion answered")
	}
	bad = ok
	bad.Arrived, bad.Reported = &now, &later
	if e := ValidateDrill(bad); e["arrived_at"] == "" {
		t.Fatal("arrival before the call")
	}
	if e := ValidateDrill(DrillSubmit{NoShow: true, Reported: &now, Answers: []DrillAnswer{{}}}); len(e) != 0 {
		t.Fatalf("a no-show needs only the call time: %v", e)
	}
	if e := ValidateDrill(DrillSubmit{NoShow: true}); e["reported_at"] == "" {
		t.Fatal("call time required")
	}
}

func TestCleanParties(t *testing.T) {
	got := CleanParties([]string{" إدارة  المرافق ", "", "إدارة المرافق", "اليمامة"})
	if len(got) != 2 || got[0] != "إدارة المرافق" || got[1] != "اليمامة" {
		t.Fatalf("%v", got)
	}
}

func TestCanReopenDrill(t *testing.T) {
	now := time.Date(2026, 6, 2, 10, 0, 0, 0, time.UTC)
	ago := func(h int) *time.Time { x := now.Add(-time.Duration(h) * time.Hour); return &x }
	for _, c := range []struct {
		name        string
		admin, mine bool
		at          *time.Time
		want        bool
	}{
		{"admin, any time", true, false, ago(500), true},
		{"own, same day", false, true, ago(3), true},
		{"own, 2 days later", false, true, ago(48), false},
		{"someone else's", false, false, ago(1), false},
		{"not submitted", false, true, nil, false},
	} {
		if got := CanReopenDrill(c.admin, c.mine, c.at, now); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestParseHHMM(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"0:25": 25 * time.Minute, "1:05": 65 * time.Minute, "45": 45 * time.Minute, "١:٠٥": 65 * time.Minute, "12:00": 12 * time.Hour,
	} {
		if got, ok := ParseHHMM(in); !ok || got != want {
			t.Errorf("%q = %v %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "1:5", "1:75", "abc", "-3", "49:00"} {
		if _, ok := ParseHHMM(in); ok {
			t.Errorf("%q should be refused", in)
		}
	}
}

func TestComposeDrillTimes(t *testing.T) {
	loc := time.FixedZone("AST", 3*3600)
	day := time.Date(2026, 6, 1, 0, 0, 0, 0, loc)
	r, a, b, errs := ComposeDrillTimes(DrillClock{Day: day, Clock: "09:10", Response: "0:20", Repair: "1:05"}, loc)
	if len(errs) != 0 || r.Hour() != 9 || r.Minute() != 10 || a.Sub(*r) != 20*time.Minute || b.Sub(*a) != 65*time.Minute {
		t.Fatalf("compose: %v %v %v %v", r, a, b, errs)
	}
	if _, a, b, errs := ComposeDrillTimes(DrillClock{Day: day, Clock: "09:10"}, loc); len(errs) != 0 || a != nil || b != nil {
		t.Fatal("only the report time")
	}
	if _, _, _, errs := ComposeDrillTimes(DrillClock{Day: day, Clock: "9h"}, loc); errs["reported_clock"] == "" {
		t.Fatal("bad clock")
	}
	if _, _, _, errs := ComposeDrillTimes(DrillClock{Day: day, Clock: "09:10", Repair: "0:30"}, loc); errs["response"] == "" {
		t.Fatal("repair without response")
	}
}

func TestExtractTagNumber(t *testing.T) {
	for in, want := range map[string]string{
		"  MN-04512 ":                                 "MN-04512",
		"https://assets.example.sa/tag/77812":         "77812",
		"https://x.example/view?assetnum=A-9&lang=ar": "A-9",
		"١٢٣٤٥":                                       "12345",
		"55120\nKIDANA":                               "55120",
		"":                                            "",
	} {
		if got := ExtractTagNumber(in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}
