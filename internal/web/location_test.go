package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestLocations: map pins on work orders, assets and sites, by typing or
// pasting coordinates, and through the API.
func TestLocations(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	c := e.login("inspector@test.local")
	admin := e.login("admin@test.local")
	sites, _ := e.q.ListActiveSites(ctx)
	systems, _ := e.q.ListActiveSystems(ctx)
	groups, _ := e.q.ListActiveAssetGroups(ctx)
	form := func(ref string, extra url.Values) url.Values {
		v := url.Values{"type": {"WO"}, "ref": {ref}, "site_id": {idStr(sites[0].ID)}, "system_id": {idStr(systems[0].ID)}, "asset_group_id": {idStr(groups[0].ID)}, "asset": {"CH-77"}}
		for k, vs := range extra {
			v[k] = vs
		}
		return v
	}

	for name, extra := range map[string]url.Values{
		"latitude only":          {"lat": {"21.4"}},
		"longitude only":         {"lng": {"39.8"}},
		"latitude out of range":  {"lat": {"91"}, "lng": {"39.8"}},
		"longitude out of range": {"lat": {"21.4"}, "lng": {"200"}},
		"not a number":           {"lat": {"منى"}, "lng": {"39.8"}},
	} {
		if res := e.post(c, "/work-orders", form("WO-L0", extra)); res.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("%s: %d", name, res.StatusCode)
		}
	}
	// A pasted pair in Arabic digits.
	if res := e.post(c, "/work-orders", form("WO-L1", url.Values{"lat": {"٢١٫٤١٣٣، ٣٩٫٨٩٣٣"}})); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("pasted pair: %d", res.StatusCode)
	}
	wo := must(e.q.GetWorkOrderByRef(ctx, "WO-L1"))
	if wo.Lat == nil || *wo.Lat != 21.4133 || *wo.Lng != 39.8933 {
		t.Fatalf("pin = %v, %v", wo.Lat, wo.Lng)
	}
	// The new asset takes the work order's pin; a later order doesn't move it.
	asset := must(e.q.GetAssetByCode(ctx, "CH-77"))
	if asset.Lat == nil || *asset.Lat != 21.4133 {
		t.Fatal("the asset must take the first work order's pin")
	}
	e.post(c, "/work-orders", form("WO-L2", url.Values{"lat": {"21.5"}, "lng": {"39.9"}}))
	if a := must(e.q.GetAssetByCode(ctx, "CH-77")); *a.Lat != 21.4133 {
		t.Fatal("an asset keeps its pin")
	}
	// A work order without its own pin shows the asset's.
	e.post(c, "/work-orders", form("WO-L3", nil))
	wo3 := must(e.q.GetWorkOrderByRef(ctx, "WO-L3"))
	if _, body := e.get(c, "/work-orders/"+idStr(wo3.ID)); !strings.Contains(body, "21.413300, 39.893300") || !strings.Contains(body, "من سجل الأصل") ||
		!strings.Contains(body, "google.com/maps/search/?api=1&amp;query=21.413300,39.893300") {
		t.Fatal("the work order shows the asset's pin with a Google Maps link")
	}
	// Edit keeps the values and the change history records them.
	if _, body := e.get(c, "/work-orders/"+idStr(wo.ID)+"/edit"); !strings.Contains(body, `value="21.413300"`) {
		t.Fatal("edit form shows the pin")
	}
	upd := form("WO-L1", url.Values{"status": {"open"}, "priority": {"normal"}, "lat": {""}, "lng": {""}})
	if res := e.post(c, "/work-orders/"+idStr(wo.ID), upd); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("clear pin: %d", res.StatusCode)
	}
	if got := must(e.q.GetWorkOrder(ctx, wo.ID)); got.Lat != nil {
		t.Fatal("clearing both fields removes the pin")
	}

	// Asset page: validated, saved, shown.
	if res := e.post(c, "/assets/"+idStr(asset.ID), url.Values{"lat": {"21.4"}, "active": {"on"}}); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("asset half pin: %d", res.StatusCode)
	}
	if res := e.post(c, "/assets/"+idStr(asset.ID), url.Values{"lat": {"21.3549"}, "lng": {"39.9842"}, "active": {"on"}}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("asset pin: %d", res.StatusCode)
	}
	if _, body := e.get(c, "/assets/"+idStr(asset.ID)); !strings.Contains(body, "21.354900, 39.984200") {
		t.Fatal("the asset page shows its pin")
	}

	// Sites: pin on create and update; a bad pin changes nothing.
	if res := e.post(admin, "/admin/lookups/sites", url.Values{"name": {"موقع جديد"}, "lat": {"95"}, "lng": {"39"}}); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("site bad pin: %d", res.StatusCode)
	}
	if res := e.post(admin, "/admin/lookups/sites", url.Values{"name": {"موقع جديد"}, "lat": {"21.38"}, "lng": {"39.93"}}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("site create: %d", res.StatusCode)
	}
	st := must(e.q.GetSiteByName(ctx, "موقع جديد"))
	if st.Lat == nil || *st.Lat != 21.38 {
		t.Fatal("site pin not saved")
	}
	e.post(admin, "/admin/lookups/sites/"+idStr(st.ID), url.Values{"name": {"موقع جديد"}, "active": {"on"}, "lat": {"21.39"}})
	if got := must(e.q.GetSiteByName(ctx, "موقع جديد")); *got.Lat != 21.38 {
		t.Fatal("an invalid update must not change the site")
	}
	e.post(admin, "/admin/lookups/sites/"+idStr(st.ID), url.Values{"name": {"موقع جديد"}, "active": {"on"}, "lat": {"21.39"}, "lng": {"39.94"}})
	if got := must(e.q.GetSiteByName(ctx, "موقع جديد")); *got.Lat != 21.39 {
		t.Fatal("site pin update not saved")
	}
	if _, body := e.get(c, "/work-orders/new"); !strings.Contains(body, `&#34;`+idStr(st.ID)+`&#34;:[21.39,39.94]`) {
		t.Fatal("the work order form knows the site's centre for the map")
	}

	// Inspection GPS against the pinned location.
	e.post(c, "/work-orders/"+idStr(wo3.ID)+"/inspections", url.Values{"stage": {"after"}})
	in := must(e.q.ListInspectionsByWorkOrder(ctx, wo3.ID))[0]
	e.post(c, "/inspections/"+idStr(in.ID)+"/location", url.Values{"lat": {"21.3555"}, "lng": {"39.9842"}, "accuracy": {"10"}})
	for _, it := range must(e.q.ListInspectionItems(ctx, in.ID)) {
		e.post(c, "/inspections/"+idStr(in.ID)+"/items/"+idStr(it.CriterionID), url.Values{"rating": {"C"}})
	}
	e.post(c, "/inspections/"+idStr(in.ID)+"/submit", signOff(nil))
	if _, body := e.get(c, "/inspections/"+idStr(in.ID)); !strings.Contains(body, "67 م") || !strings.Contains(body, "في الموقع") {
		t.Fatal("the inspection shows its distance from the pin (asset moved to Arafat: ~67 m)")
	}

	// API: lat/lng in and out; leaving them out keeps the pin.
	page := e.postBody(admin, "/admin/api", url.Values{"name": {"CMMS"}})
	m := regexp.MustCompile(`readonly value="([A-Za-z0-9_-]{40,})"`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("no token")
	}
	body := `{"type":"WO","priority":"normal","site":"منى","system":"` + systems[0].Name + `","asset_group":"` + groups[0].Name + `"`
	if code, _ := e.api("PUT", "/api/v1/work-orders/API-L", m[1], body+`,"lat":21.4}`); code != http.StatusUnprocessableEntity {
		t.Fatalf("api half pin: %d", code)
	}
	if code, _ := e.api("PUT", "/api/v1/work-orders/API-L", m[1], body+`,"lat":95,"lng":39}`); code != http.StatusUnprocessableEntity {
		t.Fatalf("api bad pin: %d", code)
	}
	code, out := e.api("PUT", "/api/v1/work-orders/API-L", m[1], body+`,"lat":21.4133,"lng":39.8933}`)
	if code != http.StatusCreated || out["lat"] != 21.4133 || out["lng"] != 39.8933 {
		t.Fatalf("api create with pin: %d %v", code, out)
	}
	if code, out := e.api("PUT", "/api/v1/work-orders/API-L", m[1], body+`}`); code != http.StatusOK || out["lat"] != 21.4133 {
		t.Fatalf("api update without pin must keep it: %d %v", code, out)
	}
}
