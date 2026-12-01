package domain

import "testing"

func TestNextStep(t *testing.T) {
	tests := []struct {
		name         string
		in           StepInput
		action, tone string
		progress     int
	}{
		{"new", StepInput{Status: WOOpen}, "start_after", "neutral", 0},
		{"during done", StepInput{Status: WOInProgress, HasDuring: true}, "start_after", "neutral", 1},
		{"draft during", StepInput{Status: WOOpen, DraftDuring: true}, "continue_during", "warn", 0},
		{"draft after wins", StepInput{Status: WOInProgress, HasDuring: true, DraftDuring: true, DraftAfter: true}, "continue_after", "warn", 1},
		{"after failed, findings open", StepInput{Status: WOInProgress, HasAfter: true, OpenFindings: 2}, "", "bad", 2},
		{"after failed, findings closed", StepInput{Status: WOInProgress, HasAfter: true}, "start_after", "bad", 2},
		{"responses to verify", StepInput{Status: WOInProgress, HasAfter: true, LatestAfterPassed: true, OpenFindings: 1, Responded: 1}, "verify", "warn", 2},
		{"passed, waiting for contractor", StepInput{Status: WOCompleted, HasAfter: true, LatestAfterPassed: true, OpenFindings: 1}, "", "warn", 2},
		{"accepted, needs approval", StepInput{Status: WOAccepted, HasAfter: true, LatestAfterPassed: true}, "approve", "good", 3},
		{"approved", StepInput{Status: WOAccepted, HasAfter: true, LatestAfterPassed: true, Approved: true}, "", "good", 3},
		{"cancelled", StepInput{Status: WOCancelled, DraftAfter: true}, "", "neutral", 0},
		{"assigned during", StepInput{Status: WOOpen, DuringAssigned: true, DuringAssignee: "عبدالله"}, "start_during", "neutral", 0},
		{"accepted but a draft is left", StepInput{Status: WOAccepted, HasAfter: true, LatestAfterPassed: true, DraftDuring: true}, "continue_during", "warn", 2},
	}
	for _, tt := range tests {
		got := NextStep(tt.in)
		if got.Action != tt.action || got.Tone != tt.tone || got.Progress != tt.progress || got.Title == "" {
			t.Errorf("%s: got action=%q tone=%q progress=%d", tt.name, got.Action, got.Tone, got.Progress)
		}
	}
}

func TestNextStepDone(t *testing.T) {
	got := NextStep(StepInput{Status: WOAccepted, HasAfter: true, LatestAfterPassed: true}).Done
	if got != [4]bool{true, false, true, true} {
		t.Errorf("skipped during-work must not show as done: %v", got)
	}
}
