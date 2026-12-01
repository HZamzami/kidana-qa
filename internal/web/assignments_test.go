package web

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/HZamzami/kidana-quality/internal/db/gen"
)

// TestAssignmentsAndFindings: the supervisor assigns a named inspector, a
// failed after-work inspection books a re-inspection, the inspector closes
// the finding with photo evidence, notifications work, and an old
// contractor-portal account can no longer sign in.
func TestAssignmentsAndFindings(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	adm := e.login("admin@test.local")
	insp := e.login("inspector@test.local")
	inspUser := must(e.q.GetUserByEmail(ctx, "inspector@test.local"))

	sites, _ := e.q.ListActiveSites(ctx)
	systems, _ := e.q.ListActiveSystems(ctx)
	groups, _ := e.q.ListActiveAssetGroups(ctx)
	con := must(e.q.CreateContractor(ctx, gen.CreateContractorParams{Name: "مقاول أ"}))
	res := e.post(adm, "/work-orders", url.Values{
		"type": {"WO"}, "ref": {"WO-AS1"}, "site_id": {idStr(sites[0].ID)}, "system_id": {idStr(systems[0].ID)},
		"asset_group_id": {idStr(groups[0].ID)}, "contractor_id": {idStr(con.ID)}, "asset": {"PMP-1"}, "priority": {"emergency"},
	})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("create: %d", res.StatusCode)
	}
	wo := must(e.q.GetWorkOrderByRef(ctx, "WO-AS1"))
	if as := must(e.q.ListAssignmentsByWorkOrder(ctx, wo.ID)); len(as) != 0 {
		t.Fatal("no automatic sampling: a new work order has no assignments")
	}

	// An inspector must be named.
	e.post(adm, "/work-orders/"+idStr(wo.ID)+"/assignments", url.Values{"stage": {"after"}})
	if as := must(e.q.ListAssignmentsByWorkOrder(ctx, wo.ID)); len(as) != 0 {
		t.Fatal("an assignment without an inspector must be refused")
	}
	e.post(adm, "/work-orders/"+idStr(wo.ID)+"/assignments", url.Values{"stage": {"after"}, "assignee_id": {idStr(inspUser.ID)}})
	if _, body := e.get(insp, "/my/tasks"); !strings.Contains(body, "WO-AS1") {
		t.Fatal("the assignment shows in the inspector's tasks")
	}
	if n := must(e.q.CountUnreadNotifications(ctx, inspUser.ID)); n != 1 {
		t.Fatalf("the inspector is told about the assignment, unread=%d", n)
	}

	// A failed after-work inspection with a finding books a re-inspection.
	e.post(insp, "/work-orders/"+idStr(wo.ID)+"/inspections", url.Values{"stage": {"after"}})
	in := must(e.q.ListInspectionsByWorkOrder(ctx, wo.ID))[0]
	items := must(e.q.ListInspectionItems(ctx, in.ID))
	for i, it := range items {
		rating := "C"
		if i == 0 {
			rating = "N"
		}
		e.post(insp, "/inspections/"+idStr(in.ID)+"/items/"+idStr(it.CriterionID), url.Values{"rating": {rating}})
	}
	e.post(insp, "/inspections/"+idStr(in.ID)+"/findings", url.Values{
		"criterion_id": {idStr(items[0].CriterionID)}, "description": {"الأصل لا يعمل"}, "corrective_action": {"إصلاح وإعادة اختبار"},
	})
	if res := e.post(insp, "/inspections/"+idStr(in.ID)+"/submit", signOff(nil)); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("submit: %d", res.StatusCode)
	}
	booked := false
	for _, a := range must(e.q.ListAssignmentsByWorkOrder(ctx, wo.ID)) {
		if a.Reason == gen.AssignmentReasonReinspection && a.Status == gen.AssignmentStatusOpen && a.AssigneeID != nil {
			booked = true
		}
	}
	if !booked {
		t.Fatal("a failed after-work inspection books a re-inspection for a named inspector")
	}

	// The inspector closes the finding with a note and the contractor's photo.
	f := must(e.q.ListFindingsByWorkOrder(ctx, wo.ID))[0]
	if res := e.multipart(insp, "/findings/"+idStr(f.ID)+"/close", map[string]string{}, true); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("closing needs a note: %d", res.StatusCode)
	}
	if res := e.multipart(insp, "/findings/"+idStr(f.ID)+"/close", map[string]string{"closure_note": "استُبدلت القطعة وأُعيد الاختبار"}, true); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("close: %d", res.StatusCode)
	}
	if got := must(e.q.GetFinding(ctx, f.ID)); got.Status != gen.FindingStatusClosed {
		t.Fatal("the finding is closed")
	}
	if photos := must(e.q.ListAttachmentsByFinding(ctx, &f.ID)); len(photos) != 1 || photos[0].Purpose != "closure" {
		t.Fatal("the closing photo is kept")
	}
	viewer := e.login("viewer@test.local")
	if res := e.post(viewer, "/findings/"+idStr(f.ID)+"/reopen", nil); res.StatusCode != http.StatusForbidden {
		t.Fatalf("viewers can't reopen: %d", res.StatusCode)
	}

	// Notifications: opening one follows its link; the bell renders.
	notes := must(e.q.ListNotifications(ctx, gen.ListNotificationsParams{UserID: inspUser.ID, Limit: 10}))
	if len(notes) == 0 {
		t.Fatal("no notifications")
	}
	if res := e.post(insp, "/notifications/"+idStr(notes[0].ID)+"/open", nil); res.StatusCode != http.StatusSeeOther || !strings.HasPrefix(res.Header.Get("Location"), "/") {
		t.Fatalf("open notification: %d", res.StatusCode)
	}
	if res, body := e.get(insp, "/notifications/bell"); res.StatusCode != http.StatusOK || !strings.Contains(body, `id="bell"`) {
		t.Fatal("bell partial")
	}

	// Old contractor-portal accounts are switched off and can't sign in.
	var hash string
	if err := e.pool.QueryRow(ctx, "SELECT password_hash FROM users WHERE email = 'inspector@test.local'").Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, "INSERT INTO users (email, name, role, password_hash, contractor_id, active) VALUES ('old@test.local', 'قديم', 'contractor', $1, $2, false)", hash, con.ID); err != nil {
		t.Fatal(err)
	}
	if res := e.post(e.client(), "/login", url.Values{"email": {"old@test.local"}, "password": {testPassword}}); res.StatusCode == http.StatusSeeOther {
		t.Fatal("an old contractor account must not sign in")
	}
	if res := e.post(adm, "/admin/users", url.Values{"name": {"x"}, "email": {"new@test.local"}, "role": {"contractor"}}); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("admins can't create contractor accounts: %d", res.StatusCode)
	}
}

// multipart posts a form, optionally with one PNG in "photos".
func (e *testEnv) multipart(c *http.Client, path string, fields map[string]string, withPhoto bool) *http.Response {
	e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	if withPhoto {
		fw, _ := mw.CreateFormFile("photos", "fix.png")
		img := image.NewRGBA(image.Rect(0, 0, 8, 8))
		img.Set(1, 1, color.RGBA{181, 150, 102, 255})
		_ = png.Encode(fw, img)
	}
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
