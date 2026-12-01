package domain

import "testing"

func TestFindingAllowed(t *testing.T) {
	tests := []struct {
		status string
		action FindingAction
		staff  bool
		want   bool
	}{
		{"open", FindingClose, true, true},
		{"in_progress", FindingClose, true, true},
		{"responded", FindingClose, true, true}, // old portal records close like open ones
		{"closed", FindingClose, true, false},
		{"closed", FindingReopen, true, true},
		{"open", FindingReopen, true, false},
		{"open", FindingEdit, true, true},
		{"closed", FindingEdit, true, false},
		{"open", FindingClose, false, false}, // viewers never change findings
	}
	for _, tt := range tests {
		if got := FindingAllowed(tt.status, tt.action, tt.staff); got != tt.want {
			t.Errorf("%s/%s staff=%v: got %v", tt.status, tt.action, tt.staff, got)
		}
	}
}
