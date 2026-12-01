package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// TestLocations: site pins (typed, pasted, validated) and the inspection's
// GPS stamp, shown on a map with the site's pin for reference. Work orders
// and assets carry no pins of their own.
func TestLocations(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	c := e.login("inspector@test.local")
	admin := e.login("admin@test.local")

	// Sites: pin on create and update; a bad pin changes nothing.
	for name, v := range map[string]url.Values{
		"latitude only":          {"lat": {"21.4"}},
		"latitude out of range":  {"lat": {"95"}, "lng": {"39"}},
		"longitude out of range": {"lat": {"21.4"}, "lng": {"200"}},
		"not a number":           {"lat": {"منى"}, "lng": {"39.8"}},
	} {
		v.Set("name", "موقع جديد")
		if res := e.post(admin, "/admin/lookups/sites", v); res.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("site %s: %d", name, res.StatusCode)
		}
	}
	// A pasted pair in Arabic digits goes in the first box.
	if res := e.post(admin, "/admin/lookups/sites", url.Values{"name": {"موقع جديد"}, "lat": {"٢١٫٣٨، ٣٩٫٩٣"}}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("site create: %d", res.StatusCode)
	}
	st := must(e.q.GetSiteByName(ctx, "موقع جديد"))
	if st.Lat == nil || *st.Lat != 21.38 || *st.Lng != 39.93 {
		t.Fatalf("site pin = %v, %v", st.Lat, st.Lng)
	}
	e.post(admin, "/admin/lookups/sites/"+idStr(st.ID), url.Values{"name": {"موقع جديد"}, "active": {"on"}, "lat": {"21.39"}})
	if got := must(e.q.GetSiteByName(ctx, "موقع جديد")); *got.Lat != 21.38 {
		t.Fatal("an invalid update must not change the site")
	}
	e.post(admin, "/admin/lookups/sites/"+idStr(st.ID), url.Values{"name": {"موقع جديد"}, "active": {"on"}, "lat": {"21.39"}, "lng": {"39.94"}})
	if got := must(e.q.GetSiteByName(ctx, "موقع جديد")); *got.Lat != 21.39 {
		t.Fatal("site pin update not saved")
	}

	// The work order form has no map any more.
	if _, body := e.get(c, "/work-orders/new"); strings.Contains(body, `name="lat"`) {
		t.Fatal("work orders carry no pin")
	}

	// The inspection records where the inspector was, and shows it with the site's pin.
	systems, _ := e.q.ListActiveSystems(ctx)
	groups, _ := e.q.ListActiveAssetGroups(ctx)
	e.post(c, "/work-orders", url.Values{"type": {"WO"}, "ref": {"WO-L1"}, "site_id": {idStr(st.ID)}, "system_id": {idStr(systems[0].ID)}, "asset_group_id": {idStr(groups[0].ID)}})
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
	if !strings.Contains(body, "موقع جديد") {
		t.Fatal("the map marks the site for reference")
	}
	if _, page := e.get(c, "/work-orders/"+idStr(wo.ID)+"/print"); !strings.Contains(page, "21.355500, 39.984200") {
		t.Fatal("the print carries the inspector's location")
	}
}
