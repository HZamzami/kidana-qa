package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/HZamzami/kidana-quality/internal/dates"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
)

// توفر الخدمات: a فرضية that needs power can't start or be sent before power
// reaches the site; planning it earlier only warns.
func TestUtilityAvailability(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	admin := e.login("admin@test.local")
	insp := e.login("inspector@test.local")
	site := must(e.q.ListActiveSites(ctx))[0]
	var power gen.ListDrillScenariosRow
	for _, sc := range must(e.q.ListDrillScenarios(ctx)) {
		if sc.Name == "انقطاع الكهرباء كلي" {
			power = sc
		}
	}
	if !power.NeedsPower {
		t.Fatal("library scenario needs power")
	}
	var powerRule int64
	for _, r := range must(e.q.ListUtilityRules(ctx)) {
		if r.Utility == "power" && r.SiteID == nil {
			powerRule = r.ID
		}
	}
	start := url.Values{"scenario_id": {idStr(power.ID)}, "site_id": {idStr(site.ID)}}

	// No date set: allowed, with a warning on the run; services filled in.
	if res := e.post(admin, "/drill-utilities/"+idStr(powerRule), url.Values{"provider": {"الشركة السعودية للكهرباء"}, "available_from": {""}}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("save rule: %d", res.StatusCode)
	}
	id := e.newDrill(insp, start)
	if _, body := e.get(insp, "/drills/"+idStr(id)); !strings.Contains(body, "لم يُحدَّد بعد تاريخ توفر") {
		t.Fatal("unset date warning")
	}

	// Power comes in ten days: starting now is refused, with who and when.
	later := dates.Today().AddDate(0, 0, 10).Format("2006-01-02")
	e.post(admin, "/drill-utilities/"+idStr(powerRule), url.Values{"provider": {"الشركة السعودية للكهرباء"}, "available_from": {later}})
	res, body := e.postRead(insp, "/drills/new", start)
	if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, "لا يمكن تنفيذ هذه الفرضية قبل توفر الكهرباء من الشركة السعودية للكهرباء") {
		t.Fatalf("blocked start: %d", res.StatusCode)
	}
	// The run already open can't be sent either.
	path := "/drills/" + idStr(id)
	e.post(insp, path+"/times", url.Values{"stamp": {"reported"}})
	e.post(insp, path+"/no-show", url.Values{})
	if res, body := e.postRead(insp, path+"/submit", url.Values{}); res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, "لا يمكن تنفيذ") {
		t.Fatalf("blocked submit: %d", res.StatusCode)
	}
	// A scenario that needs nothing is not affected.
	var plain gen.ListDrillScenariosRow
	for _, sc := range must(e.q.ListDrillScenarios(ctx)) {
		if !sc.NeedsPower && !sc.NeedsWater {
			plain = sc
		}
	}
	e.newDrill(insp, url.Values{"scenario_id": {idStr(plain.ID)}, "site_id": {idStr(site.ID)}})

	// The availability page and the scenario's needs are the admin's.
	if res, body := e.get(admin, "/drill-utilities"); res.StatusCode != http.StatusOK || !strings.Contains(body, "الأمير متعب") {
		t.Fatalf("utilities page: %d", res.StatusCode)
	}
	if res, _ := e.get(insp, "/drill-utilities"); res.StatusCode != http.StatusForbidden {
		t.Fatalf("utilities for staff: %d", res.StatusCode)
	}
	// Once the date has come, the run goes ahead.
	e.post(admin, "/drill-utilities/"+idStr(powerRule), url.Values{"provider": {"الشركة السعودية للكهرباء"}, "available_from": {dates.Today().Format("2006-01-02")}})
	if res := e.post(insp, path+"/submit", url.Values{}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("submit once available: %d", res.StatusCode)
	}
	// A new run's «الخدمات المتوفرة» comes from the settings: power today,
	// water's date not set.
	id2 := e.newDrill(insp, url.Values{"scenario_id": {idStr(plain.ID)}, "site_id": {idStr(site.ID)}})
	if d := must(e.q.GetDrill(ctx, id2)); d.Services != "power" {
		t.Fatalf("services: %q", d.Services)
	}
}

// A hidden «أخرى» box must not be required: htmx validates a form before
// each autosave, so one hidden required input silently stops them all.
func TestHiddenOtherNotRequired(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	insp := e.login("inspector@test.local")
	site := must(e.q.ListActiveSites(ctx))[0]
	var plain gen.ListDrillScenariosRow
	for _, sc := range must(e.q.ListDrillScenarios(ctx)) {
		if !sc.NeedsPower && !sc.NeedsWater {
			plain = sc
		}
	}
	id := e.newDrill(insp, url.Values{"scenario_id": {idStr(plain.ID)}, "site_id": {idStr(site.ID)}})
	_, body := e.get(insp, "/drills/"+idStr(id))
	i := strings.Index(body, `name="contractor_other"`)
	if i < 0 {
		t.Fatal("details card has the outside contractor box")
	}
	start := strings.LastIndex(body[:i], "<input")
	tag := body[start : i+strings.Index(body[i:], ">")]
	if strings.Contains(tag, " required") {
		t.Fatalf("hidden «أخرى» box is required: %s", tag)
	}
}
