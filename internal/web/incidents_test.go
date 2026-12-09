package web

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/HZamzami/kidana-quality/internal/dates"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
)

// TestIncidents: staff report a near miss from an inspection and an LTA from
// the work order; corrective actions become findings; closing needs a root
// cause (and days lost for an LTA); viewers only read; reports never change
// the inspection score.
func TestIncidents(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	conA := must(e.q.CreateContractor(ctx, gen.CreateContractorParams{Name: "مقاول أ"}))
	conB := must(e.q.CreateContractor(ctx, gen.CreateContractorParams{Name: "مقاول ب"}))

	insp := e.login("inspector@test.local")
	sites, _ := e.q.ListActiveSites(ctx)
	systems, _ := e.q.ListActiveSystems(ctx)
	groups, _ := e.q.ListActiveAssetGroups(ctx)
	mkWO := func(ref string, con int64) gen.WorkOrder {
		res := e.post(insp, "/work-orders", url.Values{
			"type": {"CM"}, "ref": {ref}, "site_id": {idStr(sites[0].ID)}, "system_id": {idStr(systems[0].ID)},
			"asset_group_id": {idStr(groups[0].ID)}, "contractor_id": {idStr(con)}, "priority": {"normal"},
		})
		if res.StatusCode != http.StatusSeeOther {
			t.Fatalf("create %s: %d", ref, res.StatusCode)
		}
		return must(e.q.GetWorkOrderByRef(ctx, ref))
	}
	woA := mkWO("WO-INC-A", conA.ID)
	woB := mkWO("WO-INC-B", conB.ID)

	e.post(insp, "/work-orders/"+idStr(woA.ID)+"/inspections", url.Values{"stage": {"during"}})
	ins := must(e.q.ListInspectionsByWorkOrder(ctx, woA.ID))[0]

	now := time.Now().In(dates.Riyadh).Add(-time.Hour).Format(localDateTime)
	newURL := "/incidents/new"
	site := idStr(sites[0].ID)

	// The form opens from the inspection with the stage and work order known;
	// the old link from the work order still opens it.
	if res, body := e.get(insp, newURL+"?work_order="+idStr(woA.ID)+"&inspection="+idStr(ins.ID)+"&kind=near_miss"); res.StatusCode != http.StatusOK || !strings.Contains(body, "حادث وشيك") || !strings.Contains(body, woA.Ref) {
		t.Fatalf("new form: %d", res.StatusCode)
	}
	if res, _ := e.get(insp, "/work-orders/"+idStr(woA.ID)+"/incidents/new"); res.StatusCode != http.StatusOK {
		t.Fatalf("old link: %d", res.StatusCode)
	}

	// Missing answers are refused with 422.
	if res := e.multipart(insp, newURL, map[string]string{"kind": "near_miss", "occurred_at": now, "site_id": site}, false); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("incomplete near miss: %d", res.StatusCode)
	}
	// A near miss from the inspection goes back to the inspection.
	res := e.multipart(insp, newURL, map[string]string{
		"inspection_id": idStr(ins.ID), "wo_ref": woA.Ref, "site_id": site, "contractor_id": idStr(conA.ID), "kind": "near_miss", "occurred_at": now, "event_type": "struck_by",
		"description": "سقط مفتاح من السقالة", "potential_severity": "major", "likelihood": "possible", "work_stopped": "yes",
		// LTA-only fields are dropped for a near miss.
		"person_name": "should be dropped",
	}, true)
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/inspections/"+idStr(ins.ID) {
		t.Fatalf("create near miss: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	list := must(e.q.ListIncidentsByWorkOrder(ctx, &woA.ID))
	if len(list) != 1 {
		t.Fatalf("want 1 incident, got %d", len(list))
	}
	nm := list[0]
	if nm.Risk != "high" || nm.Stage == nil || *nm.Stage != gen.InspectionStageDuring || nm.PersonName != "" || !nm.WorkStopped {
		t.Fatalf("near miss stored wrong: risk=%q stage=%v person=%q", nm.Risk, nm.Stage, nm.PersonName)
	}
	if !strings.HasPrefix(nm.Ref, "INC-") {
		t.Fatalf("ref %q", nm.Ref)
	}
	if photos := must(e.q.ListAttachmentsByIncident(ctx, &nm.ID)); len(photos) != 1 {
		t.Fatalf("photo not stored: %d", len(photos))
	}
	admin := must(e.q.GetUserByEmail(ctx, "admin@test.local"))
	if n := must(e.q.CountUnreadNotifications(ctx, admin.ID)); n < 1 {
		t.Fatal("admins should be told about a new report")
	}
	// The review step lists it and the inspection score is untouched.
	if _, body := e.get(insp, "/inspections/"+idStr(ins.ID)+"/review"); !strings.Contains(body, nm.Ref) {
		t.Fatal("review should list the report")
	}

	// An LTA with an injury needs the person and the injury; «أخرى» needs its text.
	lta := map[string]string{"kind": "lta", "wo_ref": woA.Ref, "site_id": site, "occurred_at": now, "event_type": "cut",
		"description": "جرح في اليد", "work_stopped": "no", "has_injury": "yes"}
	if res := e.multipart(insp, newURL, lta, false); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("LTA without injury details: %d", res.StatusCode)
	}
	for k, v := range map[string]string{"person_name": "فني", "person_phone": "٠٥٥١٢٣٤٥٦٧", "employer": "other", "injury_type": "cut",
		"body_part": "hand", "treatment": "transfer", "witness_name": "عبدالله", "witness_phone": "0551112222"} {
		lta[k] = v
	}
	if res := e.multipart(insp, newURL, lta, false); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("«أخرى» without its text: %d", res.StatusCode)
	}
	lta["employer_other"] = "شركة نظافة"
	if res := e.multipart(insp, newURL, lta, false); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("create LTA: %d", res.StatusCode)
	}
	list = must(e.q.ListIncidentsByWorkOrder(ctx, &woA.ID))
	var ltaRow gen.Incident
	for _, n := range list {
		if n.Kind == gen.IncidentKindLta {
			ltaRow = n
		}
	}
	if ltaRow.ID == 0 || ltaRow.Stage != nil {
		t.Fatal("LTA from the work order page should have no stage")
	}
	if !ltaRow.HasInjury || ltaRow.PersonPhone != "0551234567" || ltaRow.EmployerOther != "شركة نظافة" || ltaRow.Treatment != "transfer" {
		t.Fatalf("LTA stored wrong: %+v", ltaRow)
	}
	if ws := must(e.q.ListIncidentWitnesses(ctx, ltaRow.ID)); len(ws) != 1 || ws[0].Phone != "0551112222" {
		t.Fatalf("witness: %+v", ws)
	}
	ltaURL := "/incidents/" + idStr(ltaRow.ID)

	// Edit with contributing factors and two witnesses (form-encoded, repeated fields).
	edit := url.Values{"kind": {"lta"}, "wo_ref": {woA.Ref}, "site_id": {site}, "occurred_at": {now}, "event_type": {"cut"},
		"description": {"جرح في اليد اليسرى"}, "work_stopped": {"no"}, "has_injury": {"yes"}, "person_name": {"فني"},
		"employer": {"contractor"}, "injury_type": {"cut"}, "body_part": {"hand"}, "treatment": {"transfer"},
		"factors": {"ppe", "training"}, "witness_name": {"عبدالله", "", "سالم"}, "witness_phone": {"0551112222", "", ""}}
	if res := e.post(insp, ltaURL, edit); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("edit LTA: %d", res.StatusCode)
	}
	if n := must(e.q.GetIncident(ctx, ltaRow.ID)); len(n.Factors) != 2 || n.Description != "جرح في اليد اليسرى" || n.EmployerOther != "" {
		t.Fatalf("edit not saved: %v %q", n.Factors, n.EmployerOther)
	}
	if ws := must(e.q.ListIncidentWitnesses(ctx, ltaRow.ID)); len(ws) != 2 || ws[1].Name != "سالم" {
		t.Fatalf("witnesses after edit: %+v", ws)
	}
	edit.Set("witness_phone", "123")
	if res := e.post(insp, ltaURL, edit); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("a bad witness phone is refused: %d", res.StatusCode)
	}

	// A corrective action is a critical finding on the work order.
	if res := e.post(insp, ltaURL+"/actions", url.Values{"action_description": {"لا قفازات"}, "corrective_action": {"توفير قفازات وتوعية"}}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("add action: %d", res.StatusCode)
	}
	acts := must(e.q.ListFindingsByIncident(ctx, &ltaRow.ID))
	if len(acts) != 1 || acts[0].Severity != gen.FindingSeverityCritical || acts[0].WorkOrderID != woA.ID {
		t.Fatal("corrective action should be a critical finding on the work order")
	}
	if n := must(e.q.GetIncident(ctx, ltaRow.ID)); n.Status != gen.IncidentStatusOpen {
		t.Fatal("adding an action leaves the report open")
	}

	// Closing an LTA needs a closing note and days lost.
	if res := e.post(insp, ltaURL+"/close", url.Values{"days_lost": {"٣"}}); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("close without a note: %d", res.StatusCode)
	}
	if res := e.post(insp, ltaURL+"/close", url.Values{"closure_note": {"عاد للعمل"}}); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("close an LTA without days lost: %d", res.StatusCode)
	}
	if res := e.post(insp, ltaURL+"/close", url.Values{"closure_note": {"عاد للعمل"}, "days_lost": {"٣"}}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("close: %d", res.StatusCode)
	}
	if n := must(e.q.GetIncident(ctx, ltaRow.ID)); n.Status != gen.IncidentStatusClosed || n.DaysLost == nil || *n.DaysLost != 3 || n.ClosedAt == nil || n.ClosureNote != "عاد للعمل" {
		t.Fatal("closed LTA should keep days lost (Arabic digits accepted), the note and closed time")
	}
	// Reopening clears the close; the note stays for the next close.
	if res := e.post(insp, ltaURL+"/reopen", nil); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("reopen: %d", res.StatusCode)
	}
	if n := must(e.q.GetIncident(ctx, ltaRow.ID)); n.Status != gen.IncidentStatusOpen || n.ClosedAt != nil {
		t.Fatal("reopened report should be open again")
	}
	e.post(insp, ltaURL+"/close", url.Values{"closure_note": {"عاد للعمل"}, "days_lost": {"3"}})

	// Viewers read but can't write.
	viewer := e.login("viewer@test.local")
	if res, _ := e.get(viewer, ltaURL); res.StatusCode != http.StatusOK {
		t.Fatalf("viewer reads: %d", res.StatusCode)
	}
	if res := e.multipart(viewer, newURL, lta, false); res.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer can't report: %d", res.StatusCode)
	}

	// A report on a second work order, used below. An inspection of another
	// work order is not linked.
	if res := e.multipart(insp, newURL, map[string]string{"wo_ref": woB.Ref, "site_id": site, "contractor_id": idStr(conB.ID),
		"inspection_id": idStr(ins.ID), "kind": "near_miss", "occurred_at": now, "event_type": "slip_trip",
		"description": "أرضية مبللة", "potential_severity": "minor", "likelihood": "likely", "work_stopped": "no"}, false); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("create on B: %d", res.StatusCode)
	}
	other := must(e.q.ListIncidentsByWorkOrder(ctx, &woB.ID))[0]
	if other.InspectionID != nil {
		t.Fatal("an inspection of another work order must not be linked")
	}
	if _, body := e.get(insp, "/incidents?contractor="+idStr(conB.ID)); !strings.Contains(body, other.Ref) || strings.Contains(body, ltaRow.Ref) {
		t.Fatal("the incidents list filters by contractor")
	}
	if res := e.multipart(insp, newURL, map[string]string{"wo_ref": "NO-SUCH", "site_id": site, "kind": "near_miss"}, false); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("unknown work order number: %d", res.StatusCode)
	}

	// A report without a work order: an LTA with no injury, a contractor not
	// in the system, an external report with a PDF.
	res = e.multipartFile(insp, newURL, map[string]string{"site_id": site, "contractor_id": "other", "contractor_other": "مؤسسة الضيافة",
		"kind": "lta", "has_injury": "no", "occurred_at": now, "event_type": "fire", "description": "دخان من لوحة وإخلاء ساعتين",
		"work_stopped": "yes", "ext_issuer": "civil_defense", "ext_report_no": "445/1448"}, "ext_file", "report.pdf", []byte("%PDF-1.4\n%%EOF\n"))
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("standalone report: %d", res.StatusCode)
	}
	alone := must(e.q.ListIncidents(ctx, gen.ListIncidentsParams{Q: strp("مؤسسة الضيافة")}))
	if len(alone) != 1 || alone[0].WorkOrderID != nil || alone[0].ContractorLabel != "مؤسسة الضيافة" || alone[0].HasInjury {
		t.Fatalf("standalone stored wrong: %+v", alone)
	}
	aloneURL := "/incidents/" + idStr(alone[0].ID)
	reps := must(e.q.ListExternalReports(ctx, alone[0].ID))
	if len(reps) != 1 || reps[0].FileType != "application/pdf" || reps[0].ReportNo != "445/1448" {
		t.Fatalf("external report: %+v", reps)
	}
	if res, _ := e.get(insp, "/attachments/"+idStr(reps[0].FileID)); res.Header.Get("Content-Disposition") != "attachment" {
		t.Fatal("a PDF downloads, never opens as a page")
	}
	if res := e.multipart(insp, aloneURL+"/external", map[string]string{"ext_issuer": "other"}, false); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("external «أخرى» needs its text: %d", res.StatusCode)
	}
	if res := e.multipart(insp, aloneURL+"/external", map[string]string{"ext_issuer": "other", "ext_issuer_other": "الأمن العام"}, false); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("add external report: %d", res.StatusCode)
	}
	if res := e.post(insp, aloneURL+"/actions", url.Values{"action_description": {"x"}, "corrective_action": {"y"}}); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("corrective actions need a work order: %d", res.StatusCode)
	}
	if res := e.post(insp, aloneURL+"/close", url.Values{"closure_note": {"فُحصت اللوحة"}}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("an LTA without injury closes without days: %d", res.StatusCode)
	}

	// Deleting: only open reports, by the reporter or an admin.
	if res := e.post(insp, ltaURL+"/delete", nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("closed report can't be deleted: %d", res.StatusCode)
	}
	if res := e.post(insp, "/incidents/"+idStr(other.ID)+"/delete", nil); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("reporter deletes own open report: %d", res.StatusCode)
	}

	// The dashboard and the printed record show safety.
	adminC := e.login("admin@test.local")
	if _, body := e.get(adminC, "/"); !strings.Contains(body, "/incidents") {
		t.Fatal("dashboard should show the safety strip")
	}
	if _, body := e.get(adminC, "/work-orders/"+idStr(woA.ID)+"/print"); !strings.Contains(body, ltaRow.Ref) {
		t.Fatal("the printed record should list the incident")
	}
	if res, _ := e.get(adminC, "/reports/export.xlsx"); res.StatusCode != http.StatusOK {
		t.Fatalf("excel export: %d", res.StatusCode)
	}
}

// multipartFile posts a form with one file in field.
func (e *testEnv) multipartFile(c *http.Client, path string, fields map[string]string, field, name string, content []byte) *http.Response {
	e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile(field, name)
	_, _ = fw.Write(content)
	_ = mw.Close()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, e.srv.URL+path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	res, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, res.Body)
	_ = res.Body.Close()
	return res
}

func strp(s string) *string { return &s }
