package web

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

// TestLocations: nobody types coordinates (sites, work orders and assets
// carry none); the inspection records where the inspector was and shows it
// on a map with links.
func TestLocations(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	c := e.login("inspector@test.local")
	admin := e.login("admin@test.local")

	// The four sites, and no map on the site settings page.
	if _, body := e.get(admin, "/admin/lookups/sites"); strings.Contains(body, `name="lat"`) || !strings.Contains(body, "حمى المشاعر") {
		t.Fatal("sites: the four places and no pin fields")
	}
	sites := must(e.q.ListSites(ctx))
	if len(sites) != 4 {
		t.Fatalf("want 4 sites, got %d", len(sites))
	}
	st := must(e.q.GetSiteByName(ctx, "منى"))

	// The work order form has no map any more.
	if _, body := e.get(c, "/work-orders/new"); strings.Contains(body, `name="lat"`) {
		t.Fatal("work orders carry no pin")
	}

	// The inspection records where the inspector was, and shows it with the site's pin.
	systems, _ := e.q.ListActiveSystems(ctx)
	groups, _ := e.q.ListActiveAssetGroups(ctx)
	e.post(c, "/work-orders", url.Values{"type": {"CM"}, "ref": {"WO-L1"}, "site_id": {idStr(st.ID)}, "system_id": {idStr(systems[0].ID)}, "asset_group_id": {idStr(groups[0].ID)}})
	wo := must(e.q.GetWorkOrderByRef(ctx, "WO-L1"))
	e.post(c, "/work-orders/"+idStr(wo.ID)+"/inspections", url.Values{"stage": {"after"}})
	in := must(e.q.ListInspectionsByWorkOrder(ctx, wo.ID))[0]
	e.post(c, "/inspections/"+idStr(in.ID)+"/location", url.Values{"lat": {"21.3555"}, "lng": {"39.9842"}, "accuracy": {"10"}})
	for _, it := range must(e.q.ListInspectionItems(ctx, in.ID)) {
		e.post(c, "/inspections/"+idStr(in.ID)+"/items/"+idStr(it.CriterionID), url.Values{"rating": {"C"}})
	}
	e.post(c, "/inspections/"+idStr(in.ID)+"/submit", signOff(nil))
	_, body := e.get(c, "/inspections/"+idStr(in.ID))
	if !strings.Contains(body, "21.355500, 39.984200") || !strings.Contains(body, "google.com/maps/search/?api=1&amp;query=21.355500,39.984200") {
		t.Fatal("the inspection shows the GPS fix with a Google Maps link")
	}
	if _, page := e.get(c, "/work-orders/"+idStr(wo.ID)+"/print"); !strings.Contains(page, "21.355500, 39.984200") {
		t.Fatal("the print carries the inspector's location")
	}
}
