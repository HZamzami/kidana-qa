package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/HZamzami/kidana-quality/internal/appctx"
	"github.com/HZamzami/kidana-quality/internal/dates"
	"github.com/HZamzami/kidana-quality/internal/db"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
	"github.com/HZamzami/kidana-quality/internal/domain"
	"github.com/HZamzami/kidana-quality/internal/excel"
	"github.com/HZamzami/kidana-quality/internal/views"
)

// خطط الفرضيات: the drill sheet's rows with their targets. Staff see them and
// start runs from them; admins edit and import them.

func planLabel(p gen.GetDrillPlanRow) string {
	return "#" + strconv.Itoa(int(p.PlanNo)) + " · " + p.ScenarioName
}

// planDrillValues fills a new drill's form from a plan.
func planDrillValues(p gen.GetDrillPlanRow) views.DrillNewValues {
	v := views.DrillNewValues{
		Scenario: idStr(p.ScenarioID), Location: p.Location, Consultant: p.Consultant,
		Plan: idStr(p.ID), PlanLabel: planLabel(p),
	}
	if p.SiteID != nil {
		v.Site = idStr(*p.SiteID)
	}
	if p.SystemID != nil {
		v.System = idStr(*p.SystemID)
	}
	switch {
	case p.ContractorID != nil:
		v.Contractor = idStr(*p.ContractorID)
	case p.ContractorOther != "":
		v.Contractor, v.ContractorOther = domain.OtherKey, p.ContractorOther
	}
	return v
}

func (s *Server) drillPlans(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query()
	f := views.DrillPlanFilter{Site: q.Get("site"), System: q.Get("system"), Scenario: q.Get("scenario"),
		Contractor: q.Get("contractor"), Q: strings.TrimSpace(q.Get("q")), Behind: q.Get("behind") == "1"}
	rows, err := s.q.ListDrillPlans(ctx, gen.ListDrillPlansParams{
		SiteID: optQueryID(f.Site), SystemID: optQueryID(f.System), ScenarioID: optQueryID(f.Scenario),
		ContractorID: optQueryID(f.Contractor), Q: f.Q, ActiveOnly: q.Get("all") != "1",
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if f.Behind {
		kept := rows[:0]
		for _, p := range rows {
			if (domain.PlanProgress{Done: int(p.Done), Target: int(p.TargetRuns)}).Behind() {
				kept = append(kept, p)
			}
		}
		rows = kept
	}
	sites, contractors, scenarios, systems, err := s.drillFilterOptions(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	d := views.DrillPlansData{Rows: rows, F: f, Sites: sites, Contractors: contractors, Scenarios: scenarios, Systems: systems,
		Blocked: map[int64]string{}}
	rules, err := s.utilityRules(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	for _, p := range rows {
		if p.SiteID == nil {
			continue
		}
		need := domain.UtilityNeed{Power: p.NeedsPower, Water: p.NeedsWater, WaterPoint: p.WaterPoint}
		if bs, _ := domain.UtilityBlocks(need, *p.SiteID, dates.Today(), rules); len(bs) > 0 {
			d.Blocked[p.ID] = utilityText(ctx, bs[0])
		}
	}
	for _, p := range rows {
		d.Total.Target += int(p.TargetRuns)
		d.Total.Done += min(int(p.Done), int(p.TargetRuns))
	}
	s.render(w, r, http.StatusOK, views.DrillPlansPage(d))
}

func optQueryID(v string) *int64 {
	if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
		return &id
	}
	return nil
}

func (s *Server) planForm(w http.ResponseWriter, r *http.Request, status int, d views.DrillPlanFormData) {
	ctx := r.Context()
	lk, err := s.lookupOptions(ctx, false)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	_, contractors, scenarios, _, err := s.drillFilterOptions(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	d.Sites, d.Systems, d.Contractors, d.Scenarios = lk.Sites, lk.Systems, contractors, scenarios
	s.render(w, r, status, views.DrillPlanForm(d))
}

func (s *Server) drillPlanNew(w http.ResponseWriter, r *http.Request) {
	next := 1
	if rows, err := s.q.ListDrillPlans(r.Context(), gen.ListDrillPlansParams{}); err == nil {
		for _, p := range rows {
			next = max(next, int(p.PlanNo)+1)
		}
	}
	s.planForm(w, r, http.StatusOK, views.DrillPlanFormData{V: views.DrillPlanValues{
		No: strconv.Itoa(next), Target: "1", DrillType: appctx.T(r.Context(), "فرضية تشغيلية"), Active: true,
	}})
}

func (s *Server) drillPlanEdit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	p, err := s.q.GetDrillPlan(r.Context(), id)
	if err != nil {
		s.dbError(w, r, err)
		return
	}
	v := views.DrillPlanValues{
		No: strconv.Itoa(int(p.PlanNo)), DrillType: p.DrillType, Sector: p.OwnerSector, Department: p.OwnerDepartment,
		Location: p.Location, Scenario: idStr(p.ScenarioID), Consultant: p.Consultant, Target: strconv.Itoa(int(p.TargetRuns)),
		Active: p.Active, ContractorOther: p.ContractorOther,
	}
	if p.SiteID != nil {
		v.Site = idStr(*p.SiteID)
	}
	if p.SystemID != nil {
		v.System = idStr(*p.SystemID)
	}
	if p.ContractorID != nil {
		v.Contractor = idStr(*p.ContractorID)
	} else if p.ContractorOther != "" {
		v.Contractor = domain.OtherKey
	}
	s.planForm(w, r, http.StatusOK, views.DrillPlanFormData{ID: id, V: v, Done: int(p.Done)})
}

func (s *Server) drillPlanSave(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var id int64
	if r.PathValue("id") != "" {
		var ok bool
		if id, ok = pathID(r, "id"); !ok {
			s.notFound(w, r)
			return
		}
	}
	f := newForm(r)
	v := views.DrillPlanValues{
		No: domain.ASCIIDigits(f.Str("plan_no")), DrillType: f.Str("drill_type"), Sector: f.Str("owner_sector"),
		Department: f.Str("owner_department"), Site: f.Str("site_id"), Location: f.Str("location"), System: f.Str("system_id"),
		Scenario: f.Str("scenario_id"), Contractor: f.Str("contractor_id"), Consultant: f.Str("consultant"),
		Target: domain.ASCIIDigits(f.Str("target_runs")), Active: id == 0 || f.Bool("active"),
	}
	contractorID, contractorOther := readDrillContractor(f)
	v.ContractorOther = contractorOther
	no, _ := strconv.Atoi(v.No)
	target, err := strconv.Atoi(v.Target)
	if err != nil {
		target = -1
	}
	scenarioID := f.OptID("scenario_id")
	for k, msg := range domain.ValidatePlan(domain.PlanInput{
		No: no, Target: target, DrillType: v.DrillType, Sector: v.Sector, Department: v.Department, Location: v.Location,
		Consultant: v.Consultant, ContractorOther: contractorOther, HasScenario: scenarioID != nil,
	}) {
		f.Errors[k] = appctx.T(ctx, msg)
	}
	if !f.Valid() {
		s.planForm(w, r, http.StatusUnprocessableEntity, views.DrillPlanFormData{ID: id, V: v, Errors: f.Errors})
		return
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		p := gen.UpdateDrillPlanParams{
			ID: id, PlanNo: int32(no), DrillType: v.DrillType, OwnerSector: v.Sector, OwnerDepartment: v.Department, //nolint:gosec // validated
			SystemID: f.OptID("system_id"), SiteID: f.OptID("site_id"), Location: v.Location, ScenarioID: *scenarioID,
			ContractorID: contractorID, ContractorOther: contractorOther, Consultant: v.Consultant,
			TargetRuns: int32(target), Active: v.Active, //nolint:gosec // 0..100
		}
		var err error
		if id == 0 {
			id, err = q.CreateDrillPlan(ctx, gen.CreateDrillPlanParams{
				PlanNo: p.PlanNo, DrillType: p.DrillType, OwnerSector: p.OwnerSector, OwnerDepartment: p.OwnerDepartment,
				SystemID: p.SystemID, SiteID: p.SiteID, Location: p.Location, ScenarioID: p.ScenarioID, ContractorID: p.ContractorID,
				ContractorOther: p.ContractorOther, Consultant: p.Consultant, TargetRuns: p.TargetRuns,
			})
		} else {
			err = q.UpdateDrillPlan(ctx, p)
		}
		if err != nil {
			return err
		}
		s.audit(ctx, q, "drill_plan", id, "saved", map[string]any{"no": no, "target": target})
		return nil
	})
	if isUniqueViolation(err) {
		f.Errors["plan_no"] = appctx.T(ctx, "يوجد خطة بهذا الرقم")
		s.planForm(w, r, http.StatusUnprocessableEntity, views.DrillPlanFormData{ID: id, V: v, Errors: f.Errors})
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.flash(ctx, appctx.T(ctx, "تم حفظ الخطة"), "ok")
	http.Redirect(w, r, "/drill-plans", http.StatusSeeOther)
}

func (s *Server) drillPlanDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	n, err := s.q.DeleteDrillPlan(ctx, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if n == 0 {
		s.flash(ctx, appctx.T(ctx, "لا تُحذف خطة نُفّذت منها فرضيات. أوقفها بدلاً من ذلك."), "error")
		http.Redirect(w, r, "/drill-plans/"+idStr(id), http.StatusSeeOther)
		return
	}
	s.audit(ctx, s.q, "drill_plan", id, "deleted", nil)
	s.flash(ctx, appctx.T(ctx, "تم حذف الخطة"), "ok")
	http.Redirect(w, r, "/drill-plans", http.StatusSeeOther)
}

func (s *Server) drillPlanTemplate(w http.ResponseWriter, r *http.Request) {
	f, err := excel.DrillPlansTemplate(appctx.Lang(r.Context()))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.sendWorkbook(w, r, f, "Kidana-Quality-Drill-Plans.xlsx")
}

func (s *Server) drillPlanImportPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, views.DrillPlanImport(nil))
}

const maxPlanUpload = 20 << 20

func (s *Server) drillPlanImport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	out := &views.ImportOutcome{KindLabel: appctx.T(ctx, "خطط الفرضيات")}
	r.Body = http.MaxBytesReader(w, r.Body, maxPlanUpload)
	file, hdr, err := r.FormFile("file")
	if err != nil {
		out.Error = appctx.T(ctx, "اختر ملف Excel بصيغة \u200e.xlsx لا يتجاوز 20 ميجابايت")
		s.render(w, r, http.StatusUnprocessableEntity, views.DrillPlanImport(out))
		return
	}
	defer func() { _ = file.Close() }()
	out.FileName = hdr.Filename
	res, err := excel.ParseDrillPlans(file, appctx.Lang(ctx))
	if err != nil {
		out.Error = appctx.T(ctx, "لم نتعرّف على الملف. استخدم القالب: أعمدة «رقم الفرضية» و«نوع العطل» على الأقل.")
		if !errors.Is(err, excel.ErrUnrecognised) {
			out.Error = appctx.T(ctx, "تعذّرت قراءة الملف. تأكد أنه ملف Excel بصيغة \u200e.xlsx.")
		}
		s.render(w, r, http.StatusUnprocessableEntity, views.DrillPlanImport(out))
		return
	}
	out.Warnings, out.Skipped = res.Warnings, res.Skipped
	if err := s.importDrillPlans(ctx, res, out); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.DrillPlanImport(out))
}

// importDrillPlans creates or updates plans by number, and creates or
// completes their scenarios: missing scenarios and criteria are added, a
// scenario's empty texts are filled, criteria get their expected result
// and their guidance from the matching «الاختبار …» step. One transaction.
func (s *Server) importDrillPlans(ctx context.Context, res *excel.DrillPlanResult, out *views.ImportOutcome) error {
	lang := appctx.Lang(ctx)
	var updated, newScenarios, newCriteria, reweighed int
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		lr := &lookupResolver{q: q, ctx: ctx, cache: map[string]int64{}}
		scenarioIDs := map[string]int64{}
		touched := map[int64]bool{}
		for _, row := range res.Rows {
			systemID, err := lr.optional("system", row.System)
			if err != nil {
				return err
			}
			key := excel.Norm(row.Scenario)
			scID, ok := scenarioIDs[key]
			if !ok {
				sc, err := q.GetDrillScenarioByName(ctx, row.Scenario)
				switch {
				case errors.Is(err, pgx.ErrNoRows):
					scID, err = q.CreateDrillScenario(ctx, gen.CreateDrillScenarioParams{
						Name: row.Scenario, TargetSystem: row.TargetSystem, SystemID: systemID, Description: row.Description,
						Method: row.Method, Mitigation: row.Mitigation, PassMark: domain.DrillPassMark, MeasureMethod: row.MeasureMethod,
					})
					if err != nil {
						return err
					}
					newScenarios++
				case err != nil:
					return err
				default:
					scID = sc.ID
					if err := q.FillDrillScenarioTexts(ctx, gen.FillDrillScenarioTextsParams{
						ID: scID, TargetSystem: row.TargetSystem, Description: row.Description, Method: row.Method,
						MeasureMethod: row.MeasureMethod, Mitigation: row.Mitigation, SystemID: systemID,
					}); err != nil {
						return err
					}
				}
				scenarioIDs[key] = scID
			}
			if !touched[scID] {
				touched[scID] = true
				added, rew, err := completeScenarioCriteria(ctx, q, scID, row)
				if err != nil {
					return err
				}
				newCriteria += added
				if rew {
					reweighed++
				}
			}
			var siteID *int64
			if row.Site != "" {
				id, ok, err := lr.site(row.Site)
				if err != nil {
					return err
				}
				if ok {
					siteID = &id
				} else {
					out.Warnings = append(out.Warnings, appctx.Tf(ctx, "الصف %d: الموقع «%s» غير موجود — حُفظت الخطة بلا موقع.", row.Row, row.Site))
				}
			}
			contractorID, err := lr.optional("contractor", row.Contractor)
			if err != nil {
				return err
			}
			location := row.Location
			if siteID == nil && row.Site != "" {
				location = strings.TrimSpace(row.Site + " " + row.Location)
			}
			inserted, err := q.UpsertDrillPlan(ctx, gen.UpsertDrillPlanParams{
				PlanNo: int32(row.No), DrillType: row.DrillType, OwnerSector: row.Sector, OwnerDepartment: row.Department, //nolint:gosec // ≤ 999999
				SystemID: systemID, SiteID: siteID, Location: clipRunes(location, 120), ScenarioID: scID, ContractorID: contractorID,
				Consultant: row.Consultant, TargetRuns: int32(row.Target), //nolint:gosec // 0..100
			})
			if err != nil {
				return err
			}
			if inserted {
				out.Created++
			} else {
				updated++
			}
		}
		out.Extra = append(out.Extra, lr.created...)
		s.audit(ctx, q, "drill_plan", 0, "imported", map[string]any{
			"created": out.Created, "updated": updated, "scenarios": newScenarios, "criteria": newCriteria,
		})
		return nil
	})
	if err != nil {
		return err
	}
	if updated > 0 {
		out.Extra = append([]string{appctx.Tf(ctx, "حُدّثت %s موجودة.", domain.CountIn(lang, updated, domain.NounPlan))}, out.Extra...)
	}
	if newScenarios > 0 || newCriteria > 0 {
		out.Extra = append(out.Extra, appctx.Tf(ctx, "سيناريوهات جديدة: %d · معايير جديدة: %d", newScenarios, newCriteria))
	}
	if reweighed > 0 {
		out.Extra = append(out.Extra, appctx.Tf(ctx, "أُضيفت معايير إلى %d سيناريو موجود فوُزّعت أوزانه بالتساوي وأعيد احتساب فرضياته. راجعها في مكتبة السيناريوهات.", reweighed))
	}
	return nil
}

// completeScenarioCriteria adds the sheet's missing criteria to a scenario
// and fills their expected result and guidance. When criteria are added the
// weights are split evenly and past runs recalculated; reweighed says so
// for a scenario that already had criteria.
func completeScenarioCriteria(ctx context.Context, q *gen.Queries, scID int64, row excel.DrillPlanRow) (added int, reweighed bool, err error) {
	lines := domain.ParseExpectedBullets(row.Expected)
	steps := domain.ParseTestSteps(row.Method)
	cur, err := q.ListDrillCriteria(ctx, scID)
	if err != nil {
		return 0, false, err
	}
	var active []gen.DrillCriterium
	for _, c := range cur {
		if c.Active {
			active = append(active, c)
		}
	}
	had := len(active) > 0
	for _, l := range lines {
		var found *gen.DrillCriterium
		for i := range active {
			if domain.SameLabel(active[i].Label, l.Label) {
				found = &active[i]
				break
			}
		}
		if found == nil {
			if len(active) >= domain.MaxDrillCriteria {
				continue
			}
			nid, err := q.AddDrillCriterion(ctx, gen.AddDrillCriterionParams{
				ScenarioID: scID, Pos: int32(len(active) + 1), Label: l.Label, Expected: l.Expected, //nolint:gosec // ≤ 40
				Guidance: domain.MatchStep(l.Label, steps),
			})
			if err != nil {
				return added, false, err
			}
			active = append(active, gen.DrillCriterium{ID: nid, Label: l.Label})
			added++
			continue
		}
		if err := q.FillDrillCriterionExpected(ctx, gen.FillDrillCriterionExpectedParams{ID: found.ID, Expected: l.Expected}); err != nil {
			return added, false, err
		}
		if g := domain.MatchStep(found.Label, steps); g != "" {
			if err := q.FillDrillCriterionGuidance(ctx, gen.FillDrillCriterionGuidanceParams{ID: found.ID, Guidance: g}); err != nil {
				return added, false, err
			}
		}
	}
	if added == 0 {
		return 0, false, nil
	}
	for i, w := range domain.EvenWeights(len(active)) {
		if err := q.SetDrillCriterionWeight(ctx, gen.SetDrillCriterionWeightParams{ID: active[i].ID, Weight: w}); err != nil {
			return added, false, err
		}
	}
	sc, err := q.GetDrillScenario(ctx, scID)
	if err != nil {
		return added, false, err
	}
	if _, err := recalcScenarioDrills(ctx, q, scID, sc.PassMark); err != nil {
		return added, false, err
	}
	return added, had, nil
}

func clipRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
