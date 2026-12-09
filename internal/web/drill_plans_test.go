package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/HZamzami/kidana-quality/internal/db/gen"
)

// خطط الفرضيات: importing the drill sheet, the target, and runs started from
// a plan counting towards it.
func TestDrillPlans(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	admin := e.login("admin@test.local")
	site := must(e.q.ListActiveSites(ctx))[0]

	header := []any{"رقم الفرضية", "نوع الفرضية", "القسم/المنظومة", "الموقع", "المقاول منفذة", "نوع العطل", "وصف السيناريو",
		"طريقة اختبار الإجراءات", "النتيجة المتوقعة", "عدد الفرضيات المستهدفة"}
	method := "يتم الاختبار كما يلي:\nالاختبار الأول: تأمين الموقع\nيؤمّن الفريق المنطقة بالحواجز.\nالاختبار الثاني: إغلاق المحبس\nيغلق الفريق المحبس الرئيسي."
	res, body := e.postXLSX(admin, "/drill-plans/import", [][]any{
		header,
		// A new scenario with two criteria and their guidance.
		{1, "فرضية تشغيلية", "شبكة المياه", site.Name + " - قسم أ", "مقاول الشبكة", "انفجار خط مياه", "انفجار في الخط الرئيسي",
			method, "• تأمين الموقع: تم عزل المنطقة\n• إغلاق المحبس: تم إيقاف التدفق", 3},
		// The library's scenario: existing criteria are matched, not added.
		{2, "فرضية تشغيلية", "", "مكان مجهول - 1", "", "انقطاع الكهرباء كلي", "", "", "• تأمين الموقع: تم", 2},
		{3, "", "", "", "", "", "", "", "", 1}, // no scenario: skipped
	})
	if res.StatusCode != http.StatusOK || !strings.Contains(body, "مكان مجهول") {
		t.Fatalf("import: %d", res.StatusCode)
	}
	plans := must(e.q.ListDrillPlans(ctx, gen.ListDrillPlansParams{ActiveOnly: true}))
	if len(plans) != 2 {
		t.Fatalf("plans: %d", len(plans))
	}
	p1 := plans[0]
	if p1.PlanNo != 1 || p1.TargetRuns != 3 || p1.SiteID == nil || *p1.SiteID != site.ID || p1.Location != "قسم أ" ||
		p1.ContractorName != "مقاول الشبكة" || p1.SystemName != "شبكة المياه" {
		t.Fatalf("plan 1: %+v", p1)
	}
	if p2 := plans[1]; p2.SiteID != nil || p2.Location != "مكان مجهول 1" {
		t.Fatalf("unknown site kept in the location: %+v", p2)
	}
	crit := must(e.q.ListDrillCriteria(ctx, p1.ScenarioID))
	if len(crit) != 2 || crit[0].Guidance != "يؤمّن الفريق المنطقة بالحواجز." || crit[1].Expected != "تم إيقاف التدفق" || crit[0].Weight != 50 {
		t.Fatalf("new scenario's criteria: %+v", crit)
	}
	if n := len(must(e.q.ListDrillCriteria(ctx, plans[1].ScenarioID))); n != 12 {
		t.Fatalf("library scenario got criteria added: %d", n)
	}

	// Re-importing updates by number instead of adding.
	res, _ = e.postXLSX(admin, "/drill-plans/import", [][]any{header,
		{1, "فرضية تشغيلية", "شبكة المياه", site.Name + " - قسم ب", "مقاول الشبكة", "انفجار خط مياه", "", "", "", 4}})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("re-import: %d", res.StatusCode)
	}
	p, _ := e.q.GetDrillPlan(ctx, p1.ID)
	if p.TargetRuns != 4 || p.Location != "قسم ب" || len(must(e.q.ListDrillPlans(ctx, gen.ListDrillPlansParams{}))) != 2 {
		t.Fatalf("re-import updated: %+v", p)
	}

	// A run started from the plan is filled in from it and counts once sent.
	insp := e.login("inspector@test.local")
	_, form := e.get(insp, "/drills/new?plan="+idStr(p1.ID))
	if !strings.Contains(form, `name="plan_id"`) || !strings.Contains(form, "قسم ب") {
		t.Fatal("new drill not filled from the plan")
	}
	id := e.newDrill(insp, url.Values{"plan_id": {idStr(p1.ID)}, "scenario_id": {idStr(p1.ScenarioID)}, "site_id": {idStr(site.ID)},
		"contractor_id": {idStr(*p1.ContractorID)}, "location": {"قسم ب"}})
	if d := must(e.q.GetDrill(ctx, id)); d.PlanID == nil || *d.PlanID != p1.ID {
		t.Fatal("drill not linked to its plan")
	}
	path := "/drills/" + idStr(id)
	e.post(insp, path+"/times", url.Values{"stamp": {"reported"}})
	if res := e.post(insp, path+"/no-show", url.Values{}); res.StatusCode >= 400 {
		t.Fatalf("no-show: %d", res.StatusCode)
	}
	if res := e.post(insp, path+"/submit", url.Values{}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("submit: %d", res.StatusCode)
	}
	if p, _ := e.q.GetDrillPlan(ctx, p1.ID); p.Done != 1 {
		t.Fatalf("done: %d", p.Done)
	}
	if _, body := e.get(admin, "/drill-plans?behind=1"); !strings.Contains(body, "منفّذ 1 من 4") {
		t.Fatal("plans list progress")
	}
	if _, body := e.get(admin, "/drill-scenarios"); !strings.Contains(body, "منفّذ 1 من 4") {
		t.Fatal("library progress")
	}
	// A plan with runs can't be deleted; the template downloads.
	e.post(admin, "/drill-plans/"+idStr(p1.ID)+"/delete", url.Values{})
	if _, err := e.q.GetDrillPlan(ctx, p1.ID); err != nil {
		t.Fatal("a plan with runs was deleted")
	}
	if res, _ := e.get(admin, "/drill-plans/template.xlsx"); res.StatusCode != http.StatusOK {
		t.Fatalf("template: %d", res.StatusCode)
	}
	// Staff see the list; editing is the admin's.
	if res, _ := e.get(insp, "/drill-plans"); res.StatusCode != http.StatusOK {
		t.Fatalf("staff list: %d", res.StatusCode)
	}
	if res, _ := e.get(insp, "/drill-plans/"+idStr(p1.ID)); res.StatusCode != http.StatusForbidden {
		t.Fatalf("staff edit: %d", res.StatusCode)
	}
}
