package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/HZamzami/kidana-quality/internal/auth"
	"github.com/HZamzami/kidana-quality/internal/dates"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
)

// TestIncidents: staff report a near miss from an inspection and an LTA from
// the work order; corrective actions become findings; closing needs a root
// cause (and days lost for an LTA); contractors only read their own; reports
// never change the inspection score.
func TestIncidents(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	conA := must(e.q.CreateContractor(ctx, gen.CreateContractorParams{Name: "مقاول أ"}))
	conB := must(e.q.CreateContractor(ctx, gen.CreateContractorParams{Name: "مقاول ب"}))
	hash, _ := auth.HashPassword(testPassword)
	must(e.q.CreateUser(ctx, gen.CreateUserParams{Email: "con@test.local", Name: "مقاول", Role: gen.UserRoleContractor, PasswordHash: hash, ContractorID: &conA.ID}))

	insp := e.login("inspector@test.local")
	sites, _ := e.q.ListActiveSites(ctx)
	systems, _ := e.q.ListActiveSystems(ctx)
	groups, _ := e.q.ListActiveAssetGroups(ctx)
	mkWO := func(ref string, con int64) gen.WorkOrder {
		res := e.post(insp, "/work-orders", url.Values{
			"type": {"WO"}, "ref": {ref}, "site_id": {idStr(sites[0].ID)}, "system_id": {idStr(systems[0].ID)},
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
	newURL := "/work-orders/" + idStr(woA.ID) + "/incidents/new"

	// The form opens from the inspection with the stage known.
	if res, body := e.get(insp, newURL+"?inspection="+idStr(ins.ID)+"&kind=near_miss"); res.StatusCode != http.StatusOK || !strings.Contains(body, "حادث وشيك") {
		t.Fatalf("new form: %d", res.StatusCode)
	}

	// Missing answers are refused with 422.
	if res := e.multipart(insp, newURL, map[string]string{"kind": "near_miss", "occurred_at": now}, false); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("incomplete near miss: %d", res.StatusCode)
	}
	// A near miss from the inspection goes back to the inspection.
	res := e.multipart(insp, newURL, map[string]string{
		"inspection_id": idStr(ins.ID), "kind": "near_miss", "occurred_at": now, "event_type": "struck_by",
		"description": "سقط مفتاح من السقالة", "potential_severity": "major", "likelihood": "possible", "work_stopped": "yes",
		// LTA-only fields are dropped for a near miss.
		"person_name": "should be dropped",
	}, true)
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/inspections/"+idStr(ins.ID) {
		t.Fatalf("create near miss: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	list := must(e.q.ListIncidentsByWorkOrder(ctx, woA.ID))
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

	// An LTA needs the person and the injury.
	lta := map[string]string{"kind": "lta", "occurred_at": now, "event_type": "cut", "description": "جرح في اليد", "work_stopped": "no"}
	if res := e.multipart(insp, newURL, lta, false); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("LTA without injury details: %d", res.StatusCode)
	}
	for k, v := range map[string]string{"person_name": "فني", "employer": "contractor", "injury_type": "cut", "body_part": "hand", "treatment": "clinic"} {
		lta[k] = v
	}
	if res := e.multipart(insp, newURL, lta, false); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("create LTA: %d", res.StatusCode)
	}
	list = must(e.q.ListIncidentsByWorkOrder(ctx, woA.ID))
	var ltaRow gen.Incident
	for _, n := range list {
		if n.Kind == gen.IncidentKindLta {
			ltaRow = n
		}
	}
	if ltaRow.ID == 0 || ltaRow.Stage != nil {
		t.Fatal("LTA from the work order page should have no stage")
	}
	ltaURL := "/incidents/" + idStr(ltaRow.ID)

	// Edit with contributing factors (form-encoded, repeated field).
	edit := url.Values{"kind": {"lta"}, "occurred_at": {now}, "event_type": {"cut"}, "description": {"جرح في اليد اليسرى"},
		"work_stopped": {"no"}, "person_name": {"فني"}, "employer": {"contractor"}, "injury_type": {"cut"}, "body_part": {"hand"},
		"treatment": {"clinic"}, "factors": {"ppe", "training"}}
	if res := e.post(insp, ltaURL, edit); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("edit LTA: %d", res.StatusCode)
	}
	if n := must(e.q.GetIncident(ctx, ltaRow.ID)); len(n.Factors) != 2 || n.Description != "جرح في اليد اليسرى" {
		t.Fatalf("edit not saved: %v", n.Factors)
	}

	// A corrective action is a critical finding on the work order.
	if res := e.post(insp, ltaURL+"/actions", url.Values{"action_description": {"لا قفازات"}, "corrective_action": {"توفير قفازات وتوعية"}}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("add action: %d", res.StatusCode)
	}
	acts := must(e.q.ListFindingsByIncident(ctx, &ltaRow.ID))
	if len(acts) != 1 || acts[0].Severity != gen.FindingSeverityCritical || acts[0].WorkOrderID != woA.ID {
		t.Fatal("corrective action should be a critical finding on the work order")
	}
	if n := must(e.q.GetIncident(ctx, ltaRow.ID)); n.Status != gen.IncidentStatusInvestigating {
		t.Fatal("adding an action starts the investigation")
	}

	// Closing an LTA needs a root cause and days lost.
	if res := e.post(insp, ltaURL+"/status", url.Values{"status": {"closed"}}); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("close without root cause: %d", res.StatusCode)
	}
	if res := e.post(insp, ltaURL+"/status", url.Values{"status": {"closed"}, "root_cause_category": {"people"}, "days_lost": {"٣"}}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("close: %d", res.StatusCode)
	}
	if n := must(e.q.GetIncident(ctx, ltaRow.ID)); n.Status != gen.IncidentStatusClosed || n.DaysLost == nil || *n.DaysLost != 3 || n.ClosedAt == nil {
		t.Fatal("closed LTA should keep days lost (Arabic digits accepted) and closed time")
	}

	// Viewers read but can't write.
	viewer := e.login("viewer@test.local")
	if res, _ := e.get(viewer, ltaURL); res.StatusCode != http.StatusOK {
		t.Fatalf("viewer reads: %d", res.StatusCode)
	}
	if res := e.multipart(viewer, newURL, lta, false); res.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer can't report: %d", res.StatusCode)
	}

	// Contractors: read their own, never another contractor's, never write.
	con := e.login("con@test.local")
	if res, _ := e.get(con, ltaURL); res.StatusCode != http.StatusOK {
		t.Fatalf("contractor reads own: %d", res.StatusCode)
	}
	if res, body := e.get(con, "/work-orders/"+idStr(woA.ID)); res.StatusCode != http.StatusOK || strings.Contains(body, "/incidents/new") {
		t.Fatal("contractor sees the safety card without the report button")
	}
	if res := e.multipart(con, newURL, lta, false); res.StatusCode != http.StatusForbidden {
		t.Fatalf("contractor can't report: %d", res.StatusCode)
	}
	if res := e.post(con, ltaURL+"/status", url.Values{"status": {"open"}}); res.StatusCode != http.StatusForbidden {
		t.Fatalf("contractor can't investigate: %d", res.StatusCode)
	}
	bURL := "/work-orders/" + idStr(woB.ID) + "/incidents/new"
	if res := e.multipart(insp, bURL, map[string]string{"kind": "near_miss", "occurred_at": now, "event_type": "slip_trip",
		"description": "أرضية مبللة", "potential_severity": "minor", "likelihood": "likely", "work_stopped": "no"}, false); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("create on B: %d", res.StatusCode)
	}
	other := must(e.q.ListIncidentsByWorkOrder(ctx, woB.ID))[0]
	if res, _ := e.get(con, "/incidents/"+idStr(other.ID)); res.StatusCode != http.StatusNotFound {
		t.Fatalf("other contractor's incident: %d", res.StatusCode)
	}
	if _, body := e.get(con, "/incidents?contractor="+idStr(conB.ID)); strings.Contains(body, other.Ref) || !strings.Contains(body, ltaRow.Ref) {
		t.Fatal("the incidents list is scoped to the contractor")
	}

	// An inspection must belong to the work order it is reported on.
	if res := e.multipart(insp, bURL, map[string]string{"inspection_id": idStr(ins.ID), "kind": "near_miss"}, false); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("foreign inspection: %d", res.StatusCode)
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
