package web

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/HZamzami/kidana-quality/internal/appctx"
	"github.com/HZamzami/kidana-quality/internal/dates"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
	"github.com/HZamzami/kidana-quality/internal/domain"
	"github.com/HZamzami/kidana-quality/internal/views"
)

// توفر الخدمات: when power and water reach the sites, and what that means for
// الفرضيات (a run that needs a service waits for it).

func (s *Server) utilityRules(ctx context.Context) ([]domain.UtilityRule, error) {
	rows, err := s.q.ListUtilityRules(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.UtilityRule, len(rows))
	for i, r := range rows {
		out[i] = domain.UtilityRule{ID: r.ID, Utility: r.Utility, SiteID: r.SiteID, WaterPoint: r.WaterPoint, Provider: r.Provider, From: r.AvailableFrom}
	}
	return out, nil
}

// utilityText says why a run must wait, or that a date isn't set yet:
// «لا يمكن تنفيذ هذه الفرضية قبل توفر الكهرباء من … بتاريخ …».
func utilityText(ctx context.Context, b domain.UtilityBlock) string {
	what := appctx.T(ctx, domain.Label(domain.UtilityLabels, b.Utility))
	from := ""
	if b.Provider != "" {
		from = " " + appctx.Tf(ctx, "من %s", b.Provider)
	}
	if b.Unset {
		return appctx.Tf(ctx, "لم يُحدَّد بعد تاريخ توفر %s%s. تأكد من توفرها قبل البدء.", what, from)
	}
	return appctx.Tf(ctx, "لا يمكن تنفيذ هذه الفرضية قبل توفر %s%s بتاريخ %s.", what, from, dates.BothIn(appctx.Lang(ctx), *b.From))
}

// drillUtilityState is a scenario's blocks and warnings at a site on a day,
// as text.
func (s *Server) drillUtilityState(ctx context.Context, need domain.UtilityNeed, siteID int64, day time.Time) (blocks, warnings []string, err error) {
	if !need.Power && !need.Water {
		return nil, nil, nil
	}
	rules, err := s.utilityRules(ctx)
	if err != nil {
		return nil, nil, err
	}
	bs, ws := domain.UtilityBlocks(need, siteID, day, rules)
	for _, b := range bs {
		blocks = append(blocks, utilityText(ctx, b))
	}
	for _, w := range ws {
		warnings = append(warnings, utilityText(ctx, w))
	}
	return blocks, warnings, nil
}

func scenarioNeed(sc gen.DrillScenario) domain.UtilityNeed {
	return domain.UtilityNeed{Power: sc.NeedsPower, Water: sc.NeedsWater, WaterPoint: sc.WaterPoint}
}

func drillNeed(d gen.GetDrillRow) domain.UtilityNeed {
	return domain.UtilityNeed{Power: d.NeedsPower, Water: d.NeedsWater, WaterPoint: d.WaterPoint}
}

func (s *Server) utilitiesPage(w http.ResponseWriter, r *http.Request) {
	s.renderUtilities(w, r, http.StatusOK, nil)
}

func (s *Server) renderUtilities(w http.ResponseWriter, r *http.Request, status int, errs map[string]string) {
	ctx := r.Context()
	rows, err := s.q.ListUtilityRules(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	lk, err := s.lookupOptions(ctx, false)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, status, views.UtilitiesPage(views.UtilitiesData{Rows: rows, Sites: lk.Sites, Errors: errs}))
}

// utilityAdd adds a row: a site-specific or point-specific exception.
func (s *Server) utilityAdd(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	f := newForm(r)
	utility, point := f.Str("utility"), f.Str("water_point")
	if utility != domain.UtilityPower && utility != domain.UtilityWater {
		f.Errors["utility"] = appctx.T(ctx, "اختر الخدمة")
	}
	if utility == domain.UtilityPower || !slices.Contains(domain.WaterPointOrder, point) {
		point = ""
	}
	f.MaxLen("provider", 120)
	f.MaxLen("note", 300)
	from := f.OptDate("available_from")
	if !f.Valid() {
		s.renderUtilities(w, r, http.StatusUnprocessableEntity, f.Errors)
		return
	}
	id, err := s.q.CreateUtilityRule(ctx, gen.CreateUtilityRuleParams{
		Utility: utility, SiteID: f.OptID("site_id"), WaterPoint: point, Provider: f.Str("provider"), AvailableFrom: from, Note: f.Str("note"),
	})
	if isUniqueViolation(err) {
		s.renderUtilities(w, r, http.StatusUnprocessableEntity, map[string]string{"utility": appctx.T(ctx, "يوجد سطر لهذه الخدمة والموقع ونقطة المياه. عدّله بدلاً من إضافة سطر جديد.")})
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.audit(ctx, s.q, "utility", id, "created", map[string]any{"utility": utility, "point": point})
	s.flash(ctx, appctx.T(ctx, "تمت الإضافة"), "ok")
	http.Redirect(w, r, "/drill-utilities", http.StatusSeeOther)
}

func (s *Server) utilityUpdate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	f := newForm(r)
	f.MaxLen("provider", 120)
	f.MaxLen("note", 300)
	from := f.OptDate("available_from")
	if !f.Valid() {
		s.renderUtilities(w, r, http.StatusUnprocessableEntity, f.Errors)
		return
	}
	if err := s.q.UpdateUtilityRule(ctx, gen.UpdateUtilityRuleParams{ID: id, Provider: f.Str("provider"), AvailableFrom: from, Note: f.Str("note")}); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.audit(ctx, s.q, "utility", id, "updated", map[string]any{"from": f.Str("available_from"), "provider": f.Str("provider")})
	s.flash(ctx, appctx.T(ctx, "تم الحفظ"), "ok")
	http.Redirect(w, r, "/drill-utilities", http.StatusSeeOther)
}

func (s *Server) utilityDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	if err := s.q.DeleteUtilityRule(ctx, id); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.audit(ctx, s.q, "utility", id, "deleted", nil)
	s.flash(ctx, appctx.T(ctx, "تم الحذف"), "ok")
	http.Redirect(w, r, "/drill-utilities", http.StatusSeeOther)
}
