package domain

// RepeatWindowDays: a finding on the same asset and criterion as one raised
// within this many days is marked as a repeat (a root-cause signal).
const RepeatWindowDays = 90

// FindingAction is something a user can do to a finding.
type FindingAction string

const (
	FindingClose  FindingAction = "close" // inspector closes it after checking the fix
	FindingReopen FindingAction = "reopen"
	FindingEdit   FindingAction = "edit"
)

// FindingAllowed applies the finding workflow. Contractors fix findings in
// Maximo; the inspector records the evidence and closes:
//
//	open / in_progress ──close (staff)──▶ closed ──reopen (staff)──▶ open
//
// "responded" only exists on old records (from the removed contractor
// portal); it is treated like an open finding.
func FindingAllowed(status string, a FindingAction, staff bool) bool {
	open := status == "open" || status == "in_progress" || status == "responded"
	switch a {
	case FindingClose, FindingEdit:
		return staff && open
	case FindingReopen:
		return staff && status == "closed"
	}
	return false
}
