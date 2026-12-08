package domain

import (
	"testing"
	"time"
)

func TestDrillScore(t *testing.T) {
	r := func(p, f, na, ext int) []string {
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
		for range ext {
			out = append(out, DrillExternal)
		}
		return out
	}
	for _, tt := range []struct {
		name string
		in   []string
		want float64
		pass bool
	}{
		{"8 of 11 with one n/a (old system's 72.73%)", r(8, 3, 1, 0), 72.73, true},
		{"all pass", r(12, 0, 0, 0), 100, true},
		{"external is left out", r(7, 3, 0, 2), 70, true},
		{"2 of 3", r(2, 1, 0, 0), 66.67, false},
		{"no-show", r(0, 12, 0, 0), 0, false},
	} {
		got := DrillScore(tt.in)
		if got != tt.want || DrillPassed(got) != tt.pass {
			t.Errorf("%s: %v (pass %v)", tt.name, got, DrillPassed(got))
		}
	}
	if DrillScore(r(0, 0, 3, 1)) != -1 {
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
	ok := DrillSubmit{Reported: &now, Arrived: &later, Answers: []DrillAnswer{{DrillPass, ""}, {DrillFail, "no_tools"}}}
	if e := ValidateDrill(ok); len(e) != 0 {
		t.Fatalf("valid: %v", e)
	}
	bad := ok
	bad.Answers = []DrillAnswer{{DrillFail, ""}}
	if e := ValidateDrill(bad); e[""] == "" {
		t.Fatal("a fail needs a reason")
	}
	bad = ok
	bad.Answers = []DrillAnswer{{"", ""}}
	if e := ValidateDrill(bad); e[""] == "" {
		t.Fatal("every criterion answered")
	}
	bad = ok
	bad.Arrived, bad.Reported = &now, &later
	if e := ValidateDrill(bad); e["arrived_at"] == "" {
		t.Fatal("arrival before the call")
	}
	if e := ValidateDrill(DrillSubmit{NoShow: true, Reported: &now, Answers: []DrillAnswer{{"", ""}}}); len(e) != 0 {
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
