package domain

import (
	"maps"
	"slices"
	"testing"
	"time"
)

func TestValidateRecord(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	ok := RecordInput{OccurredAt: &past, ViolationType: "safety", Description: "العمل على ارتفاع بدون حزام"}
	cases := []struct {
		name string
		edit func(*RecordInput)
		want []string
	}{
		{"ok", func(*RecordInput) {}, nil},
		{"no time", func(in *RecordInput) { in.OccurredAt = nil }, []string{"occurred_at"}},
		{"future", func(in *RecordInput) { in.OccurredAt = &future }, []string{"occurred_at"}},
		{"type", func(in *RecordInput) { in.ViolationType = "x" }, []string{"violation_type"}},
		{"description", func(in *RecordInput) { in.Description = " " }, []string{"description"}},
	}
	for _, c := range cases {
		in := ok
		c.edit(&in)
		if got := slices.Sorted(maps.Keys(ValidateRecord(in, now))); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v want %v", c.name, got, c.want)
		}
	}
}

func TestRecordRepAndChanges(t *testing.T) {
	if ValidateRecordRep("now", "") != "" || ValidateRecordRep(RecordRepRefused, "رفض دون إبداء سبب") != "" {
		t.Error("valid choices")
	}
	if ValidateRecordRep(RecordRepRefused, " ") == "" || ValidateRecordRep("", "") == "" {
		t.Error("refusal needs a reason; a choice is needed")
	}
	if !RecordEditable("draft") || RecordEditable("signed") {
		t.Error("editable")
	}
	a := RecordPayload{Ref: "MHD-1", Description: "x", Photos: []string{"b", "a"}}
	b := RecordPayload{Ref: "MHD-1", Description: "x", Photos: []string{"a", "b"}}
	if ch := RecordChanges(a, b); len(ch) != 0 {
		t.Errorf("same content: %v", ch)
	}
	b.Description, b.Witnesses = "y", []string{"سالم"}
	if ch := RecordChanges(a, b); !slices.Equal(ch, []string{"وصف المخالفة", "الشهود"}) {
		t.Errorf("changes: %v", ch)
	}
}
