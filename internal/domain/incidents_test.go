package domain

import (
	"maps"
	"slices"
	"testing"
	"time"
)

func TestIncidentRisk(t *testing.T) {
	tests := []struct{ sev, like, want string }{
		{"minor", "unlikely", "low"},
		{"minor", "possible", "low"},
		{"minor", "likely", "medium"},
		{"serious", "unlikely", "low"},
		{"serious", "possible", "medium"},
		{"serious", "likely", "high"},
		{"major", "unlikely", "medium"},
		{"major", "possible", "high"},
		{"major", "likely", "high"},
		{"", "likely", ""},
		{"major", "bogus", ""},
	}
	for _, tt := range tests {
		if got := IncidentRisk(tt.sev, tt.like); got != tt.want {
			t.Errorf("IncidentRisk(%q,%q) = %q, want %q", tt.sev, tt.like, got, tt.want)
		}
	}
}

func intp(n int) *int { return &n }

func TestValidateIncident(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	past := now.Add(-2 * time.Hour)
	future := now.Add(24 * time.Hour)
	nearMiss := IncidentInput{Kind: "near_miss", OccurredAt: &past, EventType: "fall_height", Description: "سقط مفتاح",
		PotentialSeverity: "serious", Likelihood: "possible", WorkStopped: "yes"}
	lta := IncidentInput{Kind: "lta", OccurredAt: &past, EventType: "cut", Description: "جرح في اليد",
		HasInjury: "yes", PersonName: "فني", Employer: "contractor", InjuryType: "cut", BodyPart: "hand", Treatment: "transfer", WorkStopped: "no"}

	tests := []struct {
		name string
		edit func(*IncidentInput)
		base IncidentInput
		want []string // fields with errors
	}{
		{"near miss ok", func(*IncidentInput) {}, nearMiss, nil},
		{"lta ok", func(*IncidentInput) {}, lta, nil},
		{"lta days lost later is fine", func(in *IncidentInput) { in.DaysLost = nil }, lta, nil},
		{"no kind", func(in *IncidentInput) { in.Kind = "" }, nearMiss, []string{"kind"}},
		{"future date", func(in *IncidentInput) { in.OccurredAt = &future }, nearMiss, []string{"occurred_at"}},
		{"no date", func(in *IncidentInput) { in.OccurredAt = nil }, nearMiss, []string{"occurred_at"}},
		{"unknown event", func(in *IncidentInput) { in.EventType = "x" }, nearMiss, []string{"event_type"}},
		{"blank description", func(in *IncidentInput) { in.Description = "  " }, nearMiss, []string{"description"}},
		{"work stopped unanswered", func(in *IncidentInput) { in.WorkStopped = "" }, nearMiss, []string{"work_stopped"}},
		{"near miss needs matrix", func(in *IncidentInput) { in.PotentialSeverity, in.Likelihood = "", "" }, nearMiss,
			[]string{"likelihood", "potential_severity"}},
		{"near miss ignores injury fields", func(in *IncidentInput) { in.PersonName = "" }, nearMiss, nil},
		{"lta needs the person and injury", func(in *IncidentInput) {
			in.PersonName, in.Employer, in.InjuryType, in.BodyPart, in.Treatment = "", "", "", "", ""
		}, lta, []string{"body_part", "employer", "injury_type", "person_name", "treatment"}},
		{"lta without an injury needs no person", func(in *IncidentInput) {
			in.HasInjury, in.PersonName, in.Employer, in.InjuryType, in.BodyPart, in.Treatment = "no", "", "", "", "", ""
		}, lta, nil},
		{"lta must say whether someone was hurt", func(in *IncidentInput) { in.HasInjury = "" }, lta, []string{"has_injury"}},
		{"old treatment values are gone", func(in *IncidentInput) { in.Treatment = "hospital" }, lta, []string{"treatment"}},
		{"lta days over the cap", func(in *IncidentInput) { in.DaysLost = intp(181) }, lta, []string{"days_lost"}},
		{"bad factor", func(in *IncidentInput) { in.Factors = []string{"ppe", "nope"} }, lta, []string{"factors"}},
		{"good factors", func(in *IncidentInput) { in.Factors = []string{"ppe", "environment"} }, lta, nil},
	}
	for _, tt := range tests {
		in := tt.base
		tt.edit(&in)
		got := slices.Sorted(maps.Keys(ValidateIncident(in, now)))
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: errors on %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestValidateIncidentClose(t *testing.T) {
	tests := []struct {
		kind    string
		injured bool
		note    string
		days    *int
		want    []string
	}{
		{"near_miss", false, "سُدّت الفتحة", nil, nil},
		{"near_miss", false, "  ", nil, []string{"closure_note"}},
		{"lta", true, "عاد للعمل", intp(0), nil},
		{"lta", true, "عاد للعمل", nil, []string{"days_lost"}},
		{"lta", true, "عاد للعمل", intp(200), []string{"days_lost"}},
		{"lta", true, "", nil, []string{"closure_note", "days_lost"}},
		{"lta", false, "عاد العمل بعد ساعتين", nil, nil},
	}
	for _, tt := range tests {
		got := slices.Sorted(maps.Keys(ValidateIncidentClose(tt.kind, tt.injured, tt.note, tt.days)))
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s/%q: errors on %v, want %v", tt.kind, tt.note, got, tt.want)
		}
	}
}

func TestIncidentDeletable(t *testing.T) {
	if !IncidentDeletable("open", 7, 7, false) {
		t.Error("the reporter may delete an open report")
	}
	if IncidentDeletable("open", 7, 8, false) {
		t.Error("another inspector may not delete it")
	}
	if !IncidentDeletable("open", 7, 8, true) {
		t.Error("an admin may delete an open report")
	}
	if IncidentDeletable("investigating", 7, 7, true) {
		t.Error("reports under investigation are kept")
	}
	if IncidentDeletable("open", 0, 0, false) {
		t.Error("an unknown reporter must not match a zero user")
	}
}

func TestDaysSince(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	if got := DaysSince(time.Time{}, now); got != -1 {
		t.Errorf("zero time: %d", got)
	}
	if got := DaysSince(time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), now); got != -1 {
		t.Errorf("placeholder: %d", got)
	}
	if got := DaysSince(now.Add(-49*time.Hour), now); got != 2 {
		t.Errorf("49h ago: %d", got)
	}
	if got := DaysSince(now.Add(time.Hour), now); got != 0 {
		t.Errorf("future: %d", got)
	}
}

func TestIncidentLabelsComplete(t *testing.T) {
	sets := []struct {
		name   string
		order  []string
		labels map[string]string
	}{
		{"kind", IncidentKindOrder, IncidentKindLabels},
		{"kind hints", IncidentKindOrder, IncidentKindHints},
		{"status", IncidentStatusOrder, IncidentStatusLabels},
		{"event", IncidentEventOrder, IncidentEventLabels},
		{"severity", PotentialSeverityOrder, PotentialSeverityLabels},
		{"likelihood", LikelihoodOrder, LikelihoodLabels},
		{"risk", RiskOrder, RiskLabels},
		{"employer", EmployerOrder, EmployerLabels},
		{"injury", InjuryOrder, InjuryLabels},
		{"body", BodyPartOrder, BodyPartLabels},
		{"treatment", TreatmentOrder, TreatmentLabels},
		{"factor", IncidentFactorOrder, IncidentFactorLabels},
	}
	for _, s := range sets {
		if len(s.order) != len(s.labels) {
			t.Errorf("%s: %d values, %d labels", s.name, len(s.order), len(s.labels))
		}
		for _, k := range s.order {
			if s.labels[k] == "" {
				t.Errorf("%s: no label for %q", s.name, k)
			}
		}
	}
}
