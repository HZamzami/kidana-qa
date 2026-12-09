package web

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/HZamzami/kidana-quality/internal/auth"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
	"github.com/HZamzami/kidana-quality/internal/domain"
	"github.com/HZamzami/kidana-quality/internal/views"
)

// newDrillEvaluator adds a seasonal فرضيات evaluator (optionally ending on until).
func (e *testEnv) newDrillEvaluator(email string, until *time.Time) gen.User {
	e.t.Helper()
	hash, _ := auth.HashPassword(testPassword)
	return must(e.q.CreateUser(context.Background(), gen.CreateUserParams{
		Email: email, Name: "مقيّم موسمي", Role: gen.UserRoleDrillEvaluator, PasswordHash: hash, ActiveUntil: until,
	}))
}

// newDrill starts a فرضية through the form and returns its id.
func (e *testEnv) newDrill(c *http.Client, form url.Values) int64 {
	e.t.Helper()
	res := e.post(c, "/drills/new", form)
	loc := res.Header.Get("Location")
	if res.StatusCode != http.StatusSeeOther || !strings.HasPrefix(loc, "/drills/") {
		e.t.Fatalf("create drill: %d %s", res.StatusCode, loc)
	}
	id, ok := parseID(strings.TrimPrefix(loc, "/drills/"))
	if !ok {
		e.t.Fatalf("drill id in %q", loc)
	}
	return id
}

func parseID(s string) (int64, bool) {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int64(c-'0')
	}
	return n, s != ""
}

func TestDrillEvaluatorSeesOnlyDrills(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.newDrillEvaluator("frd@test.local", nil)
	frd := e.login("frd@test.local")

	if res, _ := e.get(frd, "/"); res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/drills/mine" {
		t.Fatalf("home: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	for _, p := range []string{"/work-orders", "/findings", "/incidents", "/assets", "/contractors", "/data", "/admin", "/search?q=1",
		"/my/tasks", "/inspections/1", "/reports/contractor/1", "/drill-scenarios"} {
		if res, _ := e.get(frd, p); res.StatusCode != http.StatusForbidden {
			t.Errorf("%s: %d, want 403", p, res.StatusCode)
		}
	}
	if res := e.post(frd, "/work-orders/new", url.Values{}); res.StatusCode != http.StatusForbidden {
		t.Errorf("POST outside الفرضيات: %d", res.StatusCode)
	}
	res, body := e.get(frd, "/drills/mine")
	if res.StatusCode != http.StatusOK || strings.Contains(body, `href="/work-orders"`) || !strings.Contains(body, `href="/drills"`) {
		t.Fatalf("my drills page / nav: %d", res.StatusCode)
	}
	for _, p := range []string{"/account/password", "/help", "/notifications"} {
		if res, _ := e.get(frd, p); res.StatusCode != http.StatusOK {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
	}

	// Another evaluator's فرضية is hidden.
	site := must(e.q.ListActiveSites(ctx))[0]
	sc := must(e.q.ListDrillScenarios(ctx))[0]
	insp := e.login("inspector@test.local")
	other := e.newDrill(insp, url.Values{"scenario_id": {idStr(sc.ID)}, "site_id": {idStr(site.ID)}})
	if res, _ := e.get(frd, "/drills/"+idStr(other)); res.StatusCode != http.StatusNotFound {
		t.Fatalf("someone else's drill: %d", res.StatusCode)
	}
}

func TestDrillRunAndScore(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	frdUser := e.newDrillEvaluator("frd@test.local", nil)
	con := must(e.q.CreateContractor(ctx, gen.CreateContractorParams{Name: "مقاول الفرضيات"}))
	site := must(e.q.ListActiveSites(ctx))[0]
	var sc gen.ListDrillScenariosRow
	for _, x := range must(e.q.ListDrillScenarios(ctx)) {
		if x.Name == "انقطاع الكهرباء كلي" {
			sc = x
		}
	}
	if sc.Criteria != 12 {
		t.Fatalf("library scenario criteria: %d", sc.Criteria)
	}

	// A supervisor plans it for the evaluator, who is notified.
	admin := e.login("admin@test.local")
	when := time.Now().AddDate(0, 0, 2).Format(time.DateOnly)
	id := e.newDrill(admin, url.Values{"scenario_id": {idStr(sc.ID)}, "site_id": {idStr(site.ID)}, "contractor_id": {idStr(con.ID)},
		"evaluator_id": {idStr(frdUser.ID)}, "planned_on": {when}})
	d := must(e.q.GetDrill(ctx, id))
	if d.Status != gen.DrillStatusPlanned || d.RepeatNo != 1 || !strings.HasPrefix(d.Ref, "FRD-") {
		t.Fatalf("planned drill: %s %d %s", d.Status, d.RepeatNo, d.Ref)
	}
	if n := must(e.q.CountUnreadNotifications(ctx, frdUser.ID)); n != 1 {
		t.Fatalf("evaluator notifications: %d", n)
	}

	frd := e.login("frd@test.local")
	path := "/drills/" + idStr(id)
	if res := e.post(frd, path+"/submit", url.Values{}); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("submit with nothing filled: %d", res.StatusCode)
	}
	// Times are stamped from the clock.
	start := time.Now().Add(-40 * time.Minute)
	for i, stamp := range []string{"reported", "arrived", "restored"} {
		at := start.Add(time.Duration(i*15) * time.Minute).UnixMilli()
		if res := e.post(frd, path+"/times", url.Values{"stamp": {stamp}, "now_ms": {idStr(at)}}); res.StatusCode != http.StatusOK {
			t.Fatalf("stamp %s: %d", stamp, res.StatusCode)
		}
	}
	d = must(e.q.GetDrill(ctx, id))
	tm := domain.MeasureDrill(d.ReportedAt, d.ArrivedAt, d.RestoredAt)
	if d.Status != gen.DrillStatusDraft || tm.Response == nil || *tm.Response != 15*time.Minute || *tm.Total != 30*time.Minute {
		t.Fatalf("times: %s %+v", d.Status, tm)
	}
	// 8 met, 3 not met, 1 n/a → 8/11 = 72.73% (passes at 70).
	for pos := 1; pos <= 12; pos++ {
		f := url.Values{"result": {"pass"}}
		switch {
		case pos <= 3:
			f = url.Values{"result": {"fail"}, "reason": {"no_tools"}}
		case pos == 12:
			f = url.Values{"result": {"na"}}
		}
		if res := e.post(frd, path+"/results/"+idStr(int64(pos)), f); res.StatusCode != http.StatusNoContent {
			t.Fatalf("result %d: %d", pos, res.StatusCode)
		}
	}
	if res := e.post(frd, path+"/details", url.Values{"ticket_no": {"88123"}, "parties": {"إدارة المرافق"}, "parties_other": {"اليمامة"},
		"services": {"both"}, "contractor_id": {idStr(con.ID)}}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("details: %d", res.StatusCode)
	}
	if res := e.post(frd, path+"/submit", url.Values{}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("submit: %d", res.StatusCode)
	}
	d = must(e.q.GetDrill(ctx, id))
	if d.Status != gen.DrillStatusSubmitted || d.Score == nil || *d.Score != 72.73 || d.Passed == nil || !*d.Passed ||
		d.TicketNo != "88123" || len(d.Parties) != 2 || d.Services != "both" {
		t.Fatalf("submitted: %s %v %v %q %v", d.Status, d.Score, d.Passed, d.TicketNo, d.Parties)
	}
	if res := e.post(frd, path+"/results/1", url.Values{"result": {"pass"}}); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("a submitted drill is locked: %d", res.StatusCode)
	}

	// Editing the library never rewrites a past فرضية.
	if res := e.post(admin, "/drill-scenarios/"+idStr(sc.ID), url.Values{"name": {sc.Name}, "criteria": {"معيار جديد | متوقع"}, "active": {"on"}}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("edit scenario: %d", res.StatusCode)
	}
	if rs := must(e.q.ListDrillResults(ctx, id)); len(rs) != 12 || rs[0].Label == "معيار جديد" {
		t.Fatal("library edit changed a past drill")
	}

	// A repeat at the same place is run 2.
	if res := e.post(frd, path+"/repeat", url.Values{}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("repeat: %d", res.StatusCode)
	}

	// The print page and the export open.
	if res, _ := e.get(admin, path+"/print"); res.StatusCode != http.StatusOK {
		t.Fatalf("print: %d", res.StatusCode)
	}
	if res, _ := e.get(admin, "/drills/export.xlsx"); res.StatusCode != http.StatusOK {
		t.Fatalf("export: %d", res.StatusCode)
	}
	if res, body := e.get(admin, "/drills"); res.StatusCode != http.StatusOK || !strings.Contains(body, "72.7") {
		t.Fatalf("dashboard: %d", res.StatusCode)
	}
}

func TestDrillNoShowAndScorecard(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	con := must(e.q.CreateContractor(ctx, gen.CreateContractorParams{Name: "مقاول لا يحضر"}))
	site := must(e.q.ListActiveSites(ctx))[0]
	sc := must(e.q.ListDrillScenarios(ctx))[0]
	insp := e.login("inspector@test.local")
	runNoShow := func() int64 {
		id := e.newDrill(insp, url.Values{"scenario_id": {idStr(sc.ID)}, "site_id": {idStr(site.ID)}, "contractor_id": {idStr(con.ID)}})
		p := "/drills/" + idStr(id)
		if res := e.post(insp, p+"/no-show", url.Values{}); res.StatusCode != http.StatusSeeOther {
			t.Fatalf("no-show before the call: %d", res.StatusCode)
		}
		if d := must(e.q.GetDrill(ctx, id)); d.NoShow {
			t.Fatal("no-show needs the call time first")
		}
		e.post(insp, p+"/times", url.Values{"stamp": {"reported"}})
		e.post(insp, p+"/no-show", url.Values{})
		if res := e.post(insp, p+"/submit", url.Values{}); res.StatusCode != http.StatusSeeOther {
			t.Fatalf("submit no-show: %d", res.StatusCode)
		}
		return id
	}
	id := runNoShow()
	d := must(e.q.GetDrill(ctx, id))
	if !d.NoShow || d.Score == nil || *d.Score != 0 || *d.Passed || d.ArrivedAt != nil {
		t.Fatalf("no-show result: %v %v", d.NoShow, d.Score)
	}
	for _, r := range must(e.q.ListDrillResults(ctx, id)) {
		if r.Result == nil || *r.Result != gen.DrillOutcomeFail || r.Reason != domain.ReasonNoShow {
			t.Fatal("every criterion fails with «لم يحضر المقاول»")
		}
	}

	admin := e.login("admin@test.local")
	from, to := time.Now().AddDate(0, -1, 0).Format(time.DateOnly), time.Now().AddDate(0, 0, 1).Format(time.DateOnly)
	scorePath := "/contractors/" + idStr(con.ID) + "?from=" + from + "&to=" + to
	// Two فرضيات don't count in the score yet…
	runNoShow()
	if _, body := e.get(admin, scorePath); !strings.Contains(body, "لا تدخل في التقييم العام قبل 3 فرضيات.") {
		t.Fatal("under 3 drills the part is left out")
	}
	// …the third does: all zero, so the overall score is 0.
	runNoShow()
	fromT, _ := time.Parse(time.DateOnly, from)
	toT, _ := time.Parse(time.DateOnly, to)
	rows, err := (&Server{q: e.q}).contractorScores(ctx, httptest.NewRequest(http.MethodGet, "/", nil), fromT, toT)
	if err != nil {
		t.Fatal(err)
	}
	var row views.ScoreRow
	for _, r := range rows {
		if r.ID == con.ID {
			row = r
		}
	}
	if row.Drills != 0 || row.DrillRuns != 3 || row.Composite != 0 {
		t.Fatalf("scorecard drills part: %+v", row)
	}
}

func TestSeasonalAccountEnds(t *testing.T) {
	e := setup(t)
	yesterday := time.Now().AddDate(0, 0, -1)
	e.newDrillEvaluator("old@test.local", &yesterday)
	res := e.post(e.client(), "/login", url.Values{"email": {"old@test.local"}, "password": {testPassword}})
	if res.StatusCode == http.StatusSeeOther {
		t.Fatal("an account past its end date must not sign in")
	}
	tomorrow := time.Now().AddDate(0, 0, 1)
	e.newDrillEvaluator("new@test.local", &tomorrow)
	e.login("new@test.local")
}

// TestDrillCorrections: times are corrected as the report time plus two
// durations; the evaluator can reopen their own drill within 24 hours only;
// a contractor outside the system is named but never scored; a scanned tag
// link keeps just the number; photos are filed before or after the repair.
func TestDrillCorrections(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.newDrillEvaluator("frd@test.local", nil)
	frd := e.login("frd@test.local")
	site := must(e.q.ListActiveSites(ctx))[0]
	sc := must(e.q.ListDrillScenarios(ctx))[0]

	if res := e.post(frd, "/drills/new", url.Values{"scenario_id": {idStr(sc.ID)}, "site_id": {idStr(site.ID)}, "contractor_id": {domain.OtherKey}}); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("outside contractor needs a name: %d", res.StatusCode)
	}
	id := e.newDrill(frd, url.Values{"scenario_id": {idStr(sc.ID)}, "site_id": {idStr(site.ID)},
		"contractor_id": {domain.OtherKey}, "contractor_other": {"مؤسسة الصيانة السريعة"}})
	path := "/drills/" + idStr(id)
	if d := must(e.q.GetDrill(ctx, id)); d.ContractorID != nil || d.ContractorOther != "مؤسسة الصيانة السريعة" || d.ContractorName != "مؤسسة الصيانة السريعة" {
		t.Fatalf("outside contractor: %v %q %q", d.ContractorID, d.ContractorOther, d.ContractorName)
	}

	// Durations: report at 09:10 yesterday, 0:25 to arrive, 1:05 to repair.
	yesterday := time.Now().In(time.FixedZone("AST", 3*3600)).AddDate(0, 0, -1).Format(time.DateOnly)
	times := url.Values{"mode": {"durations"}, "reported_day": {yesterday}, "reported_clock": {"09:10"}, "response": {"0:25"}, "repair": {"1:05"}}
	if res, body := e.postRead(frd, path+"/times", times); res.StatusCode != http.StatusOK || !strings.Contains(body, "1:30") {
		t.Fatalf("durations: %d", res.StatusCode)
	}
	d := must(e.q.GetDrill(ctx, id))
	tm := domain.MeasureDrill(d.ReportedAt, d.ArrivedAt, d.RestoredAt)
	if tm.Response == nil || *tm.Response != 25*time.Minute || *tm.Repair != 65*time.Minute {
		t.Fatalf("times: %+v", tm)
	}
	bad := url.Values{"mode": {"durations"}, "reported_day": {yesterday}, "reported_clock": {"09:10"}, "response": {"abc"}}
	if _, body := e.postRead(frd, path+"/times", bad); !strings.Contains(body, "ساعات:دقائق") {
		t.Fatal("a bad duration is explained")
	}
	if d2 := must(e.q.GetDrill(ctx, id)); !d2.ArrivedAt.Equal(*d.ArrivedAt) {
		t.Fatal("a bad duration changes nothing")
	}

	// A scanned link keeps the tag number; an outside contractor stays.
	if res := e.post(frd, path+"/details", url.Values{"asset_code": {"https://assets.example.sa/tag/77812"},
		"contractor_id": {domain.OtherKey}, "contractor_other": {"مؤسسة الصيانة السريعة"}}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("details: %d", res.StatusCode)
	}
	if d := must(e.q.GetDrill(ctx, id)); d.AssetCode != "77812" || d.ContractorOther == "" {
		t.Fatalf("asset code %q, contractor %q", d.AssetCode, d.ContractorOther)
	}

	// A photo filed before the repair.
	if res := e.multipartFile(frd, path+"/photos", map[string]string{"pos": "0", "phase": "before"}, "photo", "before.png", signaturePNG()); res.StatusCode != http.StatusOK {
		t.Fatalf("photo: %d", res.StatusCode)
	}
	if ps := must(e.q.ListAttachmentsByDrill(ctx, &id)); len(ps) != 1 || ps[0].Phase != "before" {
		t.Fatalf("photo phase: %+v", ps)
	}

	for _, r := range must(e.q.ListDrillResults(ctx, id)) {
		e.post(frd, path+"/results/"+idStr(int64(r.Pos)), url.Values{"result": {"pass"}})
	}
	if res := e.post(frd, path+"/submit", url.Values{}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("submit: %d", res.StatusCode)
	}
	// Outside contractors never reach a scorecard.
	today := time.Now()
	if st := must(e.q.ContractorDrillStats(ctx, gen.ContractorDrillStatsParams{DateFrom: today.AddDate(0, 0, -2), DateTo: today.AddDate(0, 0, 1)})); len(st) != 0 {
		t.Fatalf("scorecard rows: %d", len(st))
	}
	// The evaluator reopens their own drill the same day…
	if res := e.post(frd, path+"/reopen", url.Values{}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("reopen own: %d", res.StatusCode)
	}
	if res := e.post(frd, path+"/submit", url.Values{}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("resubmit: %d", res.StatusCode)
	}
	// …but not two days later.
	if _, err := e.pool.Exec(ctx, "UPDATE drills SET submitted_at = now() - interval '2 days' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	if res := e.post(frd, path+"/reopen", url.Values{}); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("reopen after 24 h: %d", res.StatusCode)
	}
	if res := e.post(e.login("admin@test.local"), path+"/reopen", url.Values{}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("admin reopen: %d", res.StatusCode)
	}
	// The dashboard filters by system.
	if res, _ := e.get(e.login("admin@test.local"), "/drills?system=1"); res.StatusCode != http.StatusOK {
		t.Fatalf("system filter: %d", res.StatusCode)
	}
}

// postRead posts a form and returns the response body.
func (e *testEnv) postRead(c *http.Client, path string, form url.Values) (*http.Response, string) {
	e.t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, e.srv.URL+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}
