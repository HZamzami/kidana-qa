package domain

import (
	"testing"
	"time"
)

func TestSummarizeDrills(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	m := func(n int) *time.Duration { d := time.Duration(n) * time.Minute; return &d }
	runs := []DrillRun{
		{Score: f(100), Response: m(10), Repair: m(30), Site: "منى", Contractor: "أ"},
		{Score: f(72.73), Response: m(20), Repair: m(40), Site: "منى", Contractor: "أ"},
		{Score: f(0), NoShow: true, Site: "عرفات", Contractor: "ب"},
		{Score: f(50), Response: m(40), Site: "عرفات", Contractor: "ب"},
	}
	st := SummarizeDrills(runs)
	if st.Runs != 4 || st.Passed != 2 || st.NoShows != 1 || st.PassRate != 50 || st.NoShowRate != 25 {
		t.Fatalf("totals %+v", st.DrillGroup)
	}
	if *st.MedianResponse != 20*time.Minute || *st.MedianRepair != 35*time.Minute {
		t.Fatalf("medians %v %v", *st.MedianResponse, *st.MedianRepair)
	}
	if st.ByContractor[0].Name != "ب" || st.ByContractor[0].PassRate != 0 {
		t.Fatalf("worst first: %+v", st.ByContractor)
	}
	if SummarizeDrills(nil).PassRate != -1 {
		t.Fatal("no runs")
	}
}

func TestTopDrillFailures(t *testing.T) {
	rs := []CriterionResult{
		{"الأدوات", DrillFail, "no_tools"}, {"الأدوات", DrillFail, "no_tools"}, {"الأدوات", DrillPass, ""},
		{"السلامة", DrillFail, "no_ppe"},
		{"الأدوات", DrillFail, ReasonNoShow}, // no-shows are left out
		{"البلاغ", DrillPass, ""},
	}
	got := TopDrillFailures(rs, 5)
	if len(got) != 2 || got[0].Label != "الأدوات" || got[0].Fails != 2 || got[0].Answered != 3 || got[0].TopReason != "no_tools" {
		t.Fatalf("%+v", got)
	}
}
