package domain

import (
	"slices"
	"strings"
	"time"
)

// محضر إثبات حالة: a formal record of a serious violation on a work order.
// The inspector writes what was found, attaches photos and witnesses, then
// signs; the contractor's representative signs too (with optional
// reservations) or is recorded as refusing, with the reason. Once signed the
// record is sealed and can't change. Usually opened from a critical finding.

const (
	RecordDraft  = "draft"
	RecordSigned = "signed"
)

// RecordInput is what the record form submits, already trimmed.
type RecordInput struct {
	OccurredAt    *time.Time
	ViolationType string
	Description   string
}

// ValidateRecord returns field → Arabic message.
func ValidateRecord(in RecordInput, now time.Time) map[string]string {
	errs := map[string]string{}
	switch {
	case in.OccurredAt == nil:
		errs["occurred_at"] = "حدّد تاريخ ووقت المخالفة"
	case in.OccurredAt.After(now.Add(10 * time.Minute)):
		errs["occurred_at"] = "التاريخ لا يمكن أن يكون في المستقبل"
	}
	if !slices.Contains(ViolationTypeOrder, in.ViolationType) {
		errs["violation_type"] = "اختر نوع المخالفة"
	}
	if strings.TrimSpace(in.Description) == "" {
		errs["description"] = "صف المخالفة كما شاهدتها"
	}
	return errs
}

// RecordEditable: only a draft can be edited, signed or deleted.
func RecordEditable(status string) bool { return status == RecordDraft }

// Rep sign choices on a record: sign now, or refused / not present.
const (
	RecordRepNow     = "now"
	RecordRepRefused = "absent" // same value as the inspection form, so the page reuses repChoice
)

// ValidateRecordRep checks the representative's part: signing now, or a
// reason why they did not sign.
func ValidateRecordRep(choice, reason string) string {
	switch choice {
	case RecordRepNow:
		return ""
	case RecordRepRefused:
		if n := len([]rune(strings.TrimSpace(reason))); n < 3 || n > 300 {
			return "اكتب سبب عدم توقيع ممثل المقاول"
		}
		return ""
	}
	return "اختر: يوقّع ممثل المقاول الآن، أو رفض التوقيع"
}

// RecordPayload is the signed snapshot of a record.
type RecordPayload struct {
	ID             int64    `json:"id"`
	Ref            string   `json:"ref"`
	WorkOrder      string   `json:"work_order"`
	Finding        int64    `json:"finding,omitempty"`
	OccurredAt     string   `json:"occurred_at"`
	Location       string   `json:"location"`
	Type           string   `json:"type"`
	Description    string   `json:"description"`
	ActionRequired string   `json:"action_required"`
	Witnesses      []string `json:"witnesses"`
	Photos         []string `json:"photos"` // storage keys of the photos (random, never reused)
}

// Normalize makes the lists non-nil so the same content always hashes the same.
func (p *RecordPayload) Normalize() {
	if p.Witnesses == nil {
		p.Witnesses = []string{}
	}
	if p.Photos == nil {
		p.Photos = []string{}
	}
	slices.Sort(p.Photos)
}

// RecordChanges lists what changed in a record since it was signed.
func RecordChanges(signed, now RecordPayload) []string {
	signed.Normalize()
	now.Normalize()
	var out []string
	add := func(changed bool, label string) {
		if changed {
			out = append(out, label)
		}
	}
	add(signed.Ref != now.Ref || signed.WorkOrder != now.WorkOrder, "رقم المحضر")
	add(signed.OccurredAt != now.OccurredAt || signed.Location != now.Location, "الوقت والمكان")
	add(signed.Type != now.Type || signed.Description != now.Description, "وصف المخالفة")
	add(signed.ActionRequired != now.ActionRequired, "الإجراء المطلوب")
	add(!slices.Equal(signed.Witnesses, now.Witnesses), "الشهود")
	add(!slices.Equal(signed.Photos, now.Photos), "الصور")
	return out
}
