package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/HZamzami/kidana-quality/internal/dates"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
	"github.com/HZamzami/kidana-quality/internal/domain"
)

// TestViolationRecords: a محضر is drafted from a critical finding, edited,
// then signed by the inspector and the contractor's representative (with
// reservations); after that it can't change, its seal verifies, and a
// refusal to sign is recorded with the reason.
func TestViolationRecords(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	con := must(e.q.CreateContractor(ctx, gen.CreateContractorParams{Name: "مقاول المحضر"}))
	insp := e.login("inspector@test.local")
	viewer := e.login("viewer@test.local")
	sites, _ := e.q.ListActiveSites(ctx)
	systems, _ := e.q.ListActiveSystems(ctx)
	groups, _ := e.q.ListActiveAssetGroups(ctx)
	if res := e.post(insp, "/work-orders", url.Values{
		"type": {"CM"}, "ref": {"WO-MHD-1"}, "site_id": {idStr(sites[0].ID)}, "system_id": {idStr(systems[0].ID)},
		"asset_group_id": {idStr(groups[0].ID)}, "contractor_id": {idStr(con.ID)}, "priority": {"normal"}, "location": {"منى - قسم أ"},
	}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("create wo: %d", res.StatusCode)
	}
	wo := must(e.q.GetWorkOrderByRef(ctx, "WO-MHD-1"))
	f := must(e.q.CreateFinding(ctx, gen.CreateFindingParams{
		WorkOrderID: wo.ID, Severity: gen.FindingSeverityCritical, Description: "عامل على ارتفاع بدون حزام أمان", CorrectiveAction: "إيقاف العمل",
	}))

	// The critical finding offers the record as the main next step; the form
	// starts from the finding.
	if _, body := e.get(insp, "/findings/"+idStr(f.ID)+"/edit"); !strings.Contains(body, "/records/new?finding="+idStr(f.ID)) {
		t.Fatal("finding page links to a new record")
	}
	if res, body := e.get(insp, "/records/new?finding="+idStr(f.ID)); res.StatusCode != http.StatusOK || !strings.Contains(body, "عامل على ارتفاع") {
		t.Fatalf("new form: %d", res.StatusCode)
	}
	if res, _ := e.get(insp, "/records/new"); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("a record needs a work order or a finding: %d", res.StatusCode)
	}
	if res, _ := e.get(viewer, "/records/new?work_order="+idStr(wo.ID)); res.StatusCode != http.StatusForbidden {
		t.Fatalf("viewers can't draft: %d", res.StatusCode)
	}

	now := time.Now().In(dates.Riyadh).Add(-30 * time.Minute).Format(localDateTime)
	base := map[string]string{"finding_id": idStr(f.ID), "occurred_at": now, "location": "منى - قسم أ"}
	if res := e.multipart(insp, "/records/new", base, false); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("missing type and description: %d", res.StatusCode)
	}
	base["violation_type"], base["violation_type_other"] = "other", ""
	base["description"] = "عامل على ارتفاع 4 م بدون حزام"
	if res := e.multipart(insp, "/records/new", base, false); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("«أخرى» needs what it is: %d", res.StatusCode)
	}
	base["violation_type"] = "safety"
	res := e.multipart(insp, "/records/new", base, true)
	if res.StatusCode != http.StatusSeeOther || !strings.HasPrefix(res.Header.Get("Location"), "/records/") {
		t.Fatalf("create: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	recs := must(e.q.ListRecordsByFinding(ctx, &f.ID))
	if len(recs) != 1 || recs[0].WorkOrderID != wo.ID || recs[0].SiteID != wo.SiteID || recs[0].ContractorID == nil ||
		*recs[0].ContractorID != con.ID || recs[0].Status != domain.RecordDraft || !strings.HasPrefix(recs[0].Ref, "MHD-") {
		t.Fatalf("record: %+v", recs)
	}
	rec := recs[0]
	path := "/records/" + idStr(rec.ID)
	if n := len(must(e.q.ListAttachmentsByRecord(ctx, &rec.ID))); n != 1 {
		t.Fatalf("photo: %d", n)
	}

	// Edit the draft: two witnesses.
	edit := url.Values{
		"occurred_at": {now}, "location": {"منى - قسم أ، المخيم 12"}, "violation_type": {"safety"},
		"description": {"عامل على ارتفاع 4 م بدون حزام أمان"}, "action_required": {"إيقاف العامل وتوفير حزام"},
		"witness_name": {"سالم", "فهد"}, "witness_phone": {"0551234567", ""},
	}
	if res := e.post(insp, path, edit); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("edit: %d", res.StatusCode)
	}
	if ws := must(e.q.ListRecordWitnesses(ctx, rec.ID)); len(ws) != 2 || ws[0].Phone != "0551234567" {
		t.Fatalf("witnesses: %+v", ws)
	}

	// Signing needs a choice for the representative.
	sign := url.Values{"sig_inspector_method": {"drawn"}, "sig_inspector_data": {sigDataURL()}, "sig_inspector_consent": {"1"}}
	if res := e.post(insp, path+"/sign", sign); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("no rep choice: %d", res.StatusCode)
	}
	sign.Set("rep_choice", "now")
	sign.Set("sig_rep_method", "typed")
	sign.Set("sig_rep_data", sigDataURL())
	sign.Set("sig_rep_name", "خالد المقاول")
	sign.Set("sig_rep_consent", "1")
	sign.Set("sig_rep_reservations", "الحزام كان في الموقع")
	if res := e.post(insp, path+"/sign", sign); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("sign: %d", res.StatusCode)
	}
	got := must(e.q.GetRecord(ctx, rec.ID))
	sigs := must(e.q.ListSignaturesByRecord(ctx, &rec.ID))
	if got.Status != domain.RecordSigned || got.SignedAt == nil || len(sigs) != 2 {
		t.Fatalf("signed: %s %d", got.Status, len(sigs))
	}
	var env domain.Envelope
	for _, s := range sigs {
		if s.Purpose == domain.SignRecordRep {
			_ = json.Unmarshal(s.Payload, &env)
			if s.Reservations != "الحزام كان في الموقع" || env.Record == nil || len(env.Record.Witnesses) != 2 || len(env.Record.Photos) != 1 {
				t.Fatalf("rep signature seals the record and reservations: %+v", env.Record)
			}
		}
	}
	// Record signatures stay off the work order's own sign-off.
	if n := len(must(e.q.ListSignaturesByWorkOrder(ctx, wo.ID))); n != 0 {
		t.Fatalf("work order signatures: %d", n)
	}
	// Verification is clean, and the page names the record.
	if _, body := e.get(insp, "/verify/"+*sigs[0].VerifyCode); !strings.Contains(body, "توقيع سليم") || !strings.Contains(body, got.Ref) {
		t.Fatal("verify a record signature")
	}
	// Signed: no more edits, photos, signing or deleting.
	if res := e.post(insp, path, edit); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("edit after signing: %d", res.StatusCode)
	}
	if res := e.post(insp, path+"/sign", sign); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("sign twice: %d", res.StatusCode)
	}
	if res := e.post(insp, path+"/delete", nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("delete after signing: %d", res.StatusCode)
	}
	// Viewers read and print.
	if res, body := e.get(viewer, path); res.StatusCode != http.StatusOK || !strings.Contains(body, got.Ref) {
		t.Fatalf("viewer show: %d", res.StatusCode)
	}
	if res, body := e.get(viewer, path+"/print"); res.StatusCode != http.StatusOK || !strings.Contains(body, "data:image/png;base64") {
		t.Fatalf("print with QR: %d", res.StatusCode)
	}
	if res, body := e.get(viewer, "/records?status=signed"); res.StatusCode != http.StatusOK || !strings.Contains(body, got.Ref) {
		t.Fatalf("list: %d", res.StatusCode)
	}

	// A second record from the work order: the representative refuses.
	res = e.multipart(insp, "/records/new", map[string]string{
		"work_order_id": idStr(wo.ID), "occurred_at": now, "violation_type": "no_permit", "description": "العمل بدون تصريح",
	}, false)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("second: %d", res.StatusCode)
	}
	var second gen.ViolationRecord
	for _, r := range must(e.q.ListRecordsByWorkOrder(ctx, wo.ID)) {
		if r.Status == domain.RecordDraft {
			second = r
		}
	}
	refuse := url.Values{"sig_inspector_method": {"drawn"}, "sig_inspector_data": {sigDataURL()}, "sig_inspector_consent": {"1"}, "rep_choice": {"absent"}}
	if res := e.post(insp, "/records/"+idStr(second.ID)+"/sign", refuse); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("refusal without a reason: %d", res.StatusCode)
	}
	refuse.Set("rep_absent_reason", "رفض التوقيع دون إبداء سبب")
	if res := e.post(insp, "/records/"+idStr(second.ID)+"/sign", refuse); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("sign with refusal: %d", res.StatusCode)
	}
	if g := must(e.q.GetRecord(ctx, second.ID)); g.RepRefusedReason == "" || len(must(e.q.ListSignaturesByRecord(ctx, &second.ID))) != 1 {
		t.Fatal("refusal is recorded; only the inspector signed")
	}
	if g := must(e.q.GetRecord(ctx, second.ID)); g.Ref == got.Ref {
		t.Fatal("refs are unique")
	}
}
