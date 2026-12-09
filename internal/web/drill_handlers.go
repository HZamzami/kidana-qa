package web

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/HZamzami/kidana-quality/internal/appctx"
	"github.com/HZamzami/kidana-quality/internal/dates"
	"github.com/HZamzami/kidana-quality/internal/db"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
	"github.com/HZamzami/kidana-quality/internal/domain"
	"github.com/HZamzami/kidana-quality/internal/excel"
	"github.com/HZamzami/kidana-quality/internal/i18n"
	"github.com/HZamzami/kidana-quality/internal/storage"
	"github.com/HZamzami/kidana-quality/internal/views"
)

// الفرضيات: unannounced drills that test how a contractor responds to a
// staged fault. Staff and seasonal فرضيات evaluators run them; they never touch
// work orders or inspection scores, and feed the contractor score as its fifth
// part. See internal/domain/drills.go.

const notifyDrillPlanned = "drill_planned"

// ---------------------------------------------------------------- access

func isMine(ctx context.Context, ids ...*int64) bool {
	me := currentUserID(ctx)
	if me == nil {
		return false
	}
	for _, id := range ids {
		if id != nil && *id == *me {
			return true
		}
	}
	return false
}

// canSeeDrill: everyone signed in, except that a فرضيات evaluator sees only
// the ones planned for them or that they started.
func canSeeDrill(ctx context.Context, d gen.GetDrillRow) bool {
	return !appctx.DrillsOnly(ctx) || isMine(ctx, d.EvaluatorID, d.CreatedBy)
}

// canFillDrill: open, and staff, or the فرضيات evaluator it belongs to.
func canFillDrill(ctx context.Context, d gen.GetDrillRow) bool {
	if d.Status == gen.DrillStatusSubmitted {
		return false
	}
	return appctx.CanEdit(ctx) || (appctx.DrillsOnly(ctx) && isMine(ctx, d.EvaluatorID, d.CreatedBy))
}

// drillFor loads the فرضية in the path if the user may see it.
func (s *Server) drillFor(w http.ResponseWriter, r *http.Request) (gen.GetDrillRow, bool) {
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return gen.GetDrillRow{}, false
	}
	d, err := s.q.GetDrill(r.Context(), id)
	if err != nil {
		s.dbError(w, r, err)
		return d, false
	}
	if !canSeeDrill(r.Context(), d) {
		s.notFound(w, r)
		return d, false
	}
	return d, true
}

// openDrill loads a فرضية the user may fill in, and marks a planned one as
// started.
func (s *Server) openDrill(w http.ResponseWriter, r *http.Request) (gen.GetDrillRow, bool) {
	ctx := r.Context()
	d, ok := s.drillFor(w, r)
	if !ok {
		return d, false
	}
	if !canFillDrill(ctx, d) {
		if d.Status == gen.DrillStatusSubmitted {
			s.badRequest(w, r, appctx.T(ctx, "أُرسلت هذه الفرضية ولا يمكن تعديلها."))
		} else {
			s.forbidden(w, r)
		}
		return d, false
	}
	if d.Status == gen.DrillStatusPlanned || d.StartedAt == nil {
		if err := s.q.StartDrill(ctx, gen.StartDrillParams{ID: d.ID, EvaluatorID: currentUserID(ctx)}); err != nil {
			s.serverError(w, r, err)
			return d, false
		}
		d.Status = gen.DrillStatusDraft
	}
	return d, true
}

func (s *Server) loadDrill(ctx context.Context, d gen.GetDrillRow) (views.DrillShowData, error) {
	v := views.DrillShowData{D: d, Times: domain.MeasureDrill(d.ReportedAt, d.ArrivedAt, d.RestoredAt)}
	var err error
	if v.Results, err = s.q.ListDrillResults(ctx, d.ID); err != nil {
		return v, err
	}
	if v.Photos, err = s.q.ListAttachmentsByDrill(ctx, &d.ID); err != nil {
		return v, err
	}
	v.Count = domain.CountDrill(drillOutcomes(v.Results))
	return v, nil
}

// weightedAnswers pairs a run's results with their criteria's current weights.
func weightedAnswers(rs []gen.ListDrillResultsRow) []domain.WeightedAnswer {
	out := make([]domain.WeightedAnswer, len(rs))
	for i, r := range rs {
		out[i] = domain.WeightedAnswer{Weight: r.Weight, Retired: r.Retired}
		if r.Result != nil {
			out[i].Result = string(*r.Result)
		}
	}
	return out
}

// drillScoreOf scores a run with its scenario's weights and pass mark;
// nil, nil when nothing counts.
func drillScoreOf(rs []gen.ListDrillResultsRow, passMark float64) (*float64, *bool) {
	v := domain.DrillScoreWeighted(weightedAnswers(rs))
	if v < 0 {
		return nil, nil
	}
	p := domain.DrillPassedAt(v, passMark)
	return &v, &p
}

// recalcScenarioDrills re-scores every submitted run of a scenario after its
// weights or pass mark changed, and returns how many scores moved.
func recalcScenarioDrills(ctx context.Context, q *gen.Queries, scenarioID int64, passMark float64) (int, error) {
	ids, err := q.ListSubmittedDrillIDs(ctx, scenarioID)
	if err != nil {
		return 0, err
	}
	changed := 0
	for _, id := range ids {
		d, err := q.GetDrill(ctx, id)
		if err != nil {
			return changed, err
		}
		rs, err := q.ListDrillResults(ctx, id)
		if err != nil {
			return changed, err
		}
		score, passed := drillScoreOf(rs, passMark)
		if eqFloatPtr(score, d.Score) && eqBoolPtr(passed, d.Passed) {
			continue
		}
		if err := q.SetDrillScore(ctx, gen.SetDrillScoreParams{ID: id, Score: score, Passed: passed}); err != nil {
			return changed, err
		}
		changed++
	}
	return changed, nil
}

func eqFloatPtr(a, b *float64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}
func eqBoolPtr(a, b *bool) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

func drillOutcomes(rs []gen.ListDrillResultsRow) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		if r.Result != nil {
			out[i] = string(*r.Result)
		}
	}
	return out
}

// ---------------------------------------------------------------- pages

func (s *Server) drillShow(w http.ResponseWriter, r *http.Request) {
	d, ok := s.drillFor(w, r)
	if !ok {
		return
	}
	s.renderDrill(w, r, http.StatusOK, d, nil)
}

func (s *Server) renderDrill(w http.ResponseWriter, r *http.Request, status int, d gen.GetDrillRow, errs map[string]string) {
	ctx := r.Context()
	v, err := s.loadDrill(ctx, d)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	v.Errors = errs
	v.Editable = canFillDrill(ctx, d)
	v.Today = dates.Today()
	v.CanReopen = d.Status == gen.DrillStatusSubmitted &&
		domain.CanReopenDrill(appctx.IsAdmin(ctx), isMine(ctx, d.EvaluatorID, d.CreatedBy), d.SubmittedAt, time.Now())
	v.CanDelete = appctx.IsAdmin(ctx) || (d.Status != gen.DrillStatusSubmitted && isMine(ctx, d.CreatedBy))
	v.CanRepeat = appctx.CanRunDrills(ctx) && d.Status == gen.DrillStatusSubmitted
	if d.Status != gen.DrillStatusSubmitted {
		if v.UtilityBlocks, v.UtilityWarnings, err = s.drillUtilityState(ctx, drillNeed(d), d.SiteID, drillDay(d)); err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	if v.Editable {
		lk, err := s.lookupOptions(ctx, true)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		v.Contractors = lk.Contractors
	}
	s.render(w, r, status, views.DrillShow(v))
}

func (s *Server) drillPrint(w http.ResponseWriter, r *http.Request) {
	d, ok := s.drillFor(w, r)
	if !ok {
		return
	}
	v, err := s.loadDrill(r.Context(), d)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.DrillPrint(v))
}

func (s *Server) drillsMine(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if !appctx.CanRunDrills(ctx) {
		http.Redirect(w, r, "/drills", http.StatusSeeOther)
		return
	}
	rows, err := s.q.ListDrills(ctx, gen.ListDrillsParams{EvaluatorID: currentUserID(ctx)})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var d views.DrillMineData
	for _, row := range rows {
		switch row.Status {
		case gen.DrillStatusPlanned:
			d.Planned = append(d.Planned, row)
		case gen.DrillStatusDraft:
			d.Drafts = append(d.Drafts, row)
		default:
			if len(d.Done) < 12 {
				d.Done = append(d.Done, row)
			}
		}
	}
	slices.Reverse(d.Planned) // nearest date first
	s.render(w, r, http.StatusOK, views.DrillsMine(d))
}

// drillFilter reads the list and dashboard filters.
func drillFilter(r *http.Request) gen.ListDrillsParams {
	q := r.URL.Query()
	p := gen.ListDrillsParams{SiteID: queryID(r, "site"), ContractorID: queryID(r, "contractor"), ScenarioID: queryID(r, "scenario"), SystemID: queryID(r, "system")}
	if st := gen.DrillStatus(q.Get("status")); st.Valid() {
		p.Status = &st
	}
	if t, err := time.Parse(time.DateOnly, q.Get("from")); err == nil {
		p.FromDate = &t
	}
	if t, err := time.Parse(time.DateOnly, q.Get("to")); err == nil {
		p.ToDate = &t
	}
	return p
}

func (s *Server) drillFilterOptions(ctx context.Context) (sites, contractors, scenarios, systems []views.Option, err error) {
	lk, err := s.lookupOptions(ctx, false)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	scs, err := s.q.ListDrillScenarios(ctx)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for _, sc := range scs {
		scenarios = append(scenarios, views.Option{Value: idStr(sc.ID), Label: sc.Name})
	}
	return lk.Sites, lk.Contractors, scenarios, lk.Systems, nil
}

func (s *Server) drillsDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if appctx.DrillsOnly(ctx) {
		http.Redirect(w, r, "/drills/mine", http.StatusSeeOther)
		return
	}
	q := r.URL.Query()
	if q.Get("from") == "" && q.Get("to") == "" {
		q.Set("from", dates.Today().AddDate(0, 0, -90).Format(time.DateOnly))
		r.URL.RawQuery = q.Encode()
	}
	p := drillFilter(r)
	p.Status = nil
	rows, err := s.q.ListDrills(ctx, p)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	d := views.DrillsDashData{Query: q}
	l := appctx.Lang(ctx)
	var runs []domain.DrillRun
	var ids []int64
	for _, row := range rows {
		switch row.Status {
		case gen.DrillStatusPlanned:
			d.Planned++
		case gen.DrillStatusDraft:
			d.Drafts++
		default:
			t := domain.MeasureDrill(row.ReportedAt, row.ArrivedAt, row.RestoredAt)
			runs = append(runs, domain.DrillRun{
				Score: row.Score, Passed: row.Passed, NoShow: row.NoShow, Response: t.Response, Repair: t.Repair,
				Site: i18n.Pick(l, row.SiteName, row.SiteNameEn), Contractor: i18n.Pick(l, row.ContractorName, row.ContractorNameEn),
				Scenario: row.ScenarioName, System: i18n.Pick(l, row.SystemName, row.SystemNameEn),
			})
			ids = append(ids, row.ID)
		}
	}
	d.Stats = domain.SummarizeDrills(runs)
	results, err := s.q.ListDrillResultsFor(ctx, ids)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	crs := make([]domain.CriterionResult, 0, len(results))
	for _, rs := range results {
		cr := domain.CriterionResult{Label: rs.Label, Reason: rs.Reason}
		if rs.Result != nil {
			cr.Result = string(*rs.Result)
		}
		crs = append(crs, cr)
	}
	d.Failures = domain.TopDrillFailures(crs, 8)
	// Plans furthest behind their target (all time, active plans).
	plans, err := s.q.ListDrillPlans(ctx, gen.ListDrillPlansParams{ActiveOnly: true})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	for _, p := range plans {
		if p.Done < p.TargetRuns {
			d.Behind = append(d.Behind, p)
			d.BehindRuns += int(p.TargetRuns - p.Done)
		}
	}
	slices.SortStableFunc(d.Behind, func(a, b gen.ListDrillPlansRow) int {
		return int((b.TargetRuns - b.Done) - (a.TargetRuns - a.Done))
	})
	d.BehindCount = len(d.Behind)
	if len(d.Behind) > 6 {
		d.Behind = d.Behind[:6]
	}
	if d.Sites, d.Contractors, d.Scenarios, d.Systems, err = s.drillFilterOptions(ctx); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.DrillsDashboard(d))
}

func (s *Server) drillsList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if appctx.DrillsOnly(ctx) {
		http.Redirect(w, r, "/drills/mine", http.StatusSeeOther)
		return
	}
	rows, err := s.q.ListDrills(ctx, drillFilter(r))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	d := views.DrillsListData{Rows: rows, Query: r.URL.Query()}
	if d.Sites, d.Contractors, d.Scenarios, d.Systems, err = s.drillFilterOptions(ctx); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.DrillsList(d))
}

func (s *Server) drillsExport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if appctx.DrillsOnly(ctx) {
		s.forbidden(w, r)
		return
	}
	rows, err := s.q.ListDrills(ctx, drillFilter(r))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	results, err := s.q.ListDrillResultsFor(ctx, ids)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	byDrill := map[int64][]excel.DrillResultExport{}
	for _, rs := range results {
		res := ""
		if rs.Result != nil {
			res = string(*rs.Result)
		}
		byDrill[rs.DrillID] = append(byDrill[rs.DrillID], excel.DrillResultExport{
			Pos: int(rs.Pos), Label: rs.Label, Expected: rs.Expected, Result: res, Reason: rs.Reason, Note: rs.Note,
			Weight: rs.Weight,
		})
		if rs.Retired {
			byDrill[rs.DrillID][len(byDrill[rs.DrillID])-1].Weight = -1
		}
	}
	l := appctx.Lang(ctx)
	items := make([]excel.DrillExport, len(rows))
	for i, row := range rows {
		t := domain.MeasureDrill(row.ReportedAt, row.ArrivedAt, row.RestoredAt)
		items[i] = excel.DrillExport{
			Ref: row.Ref, Status: string(row.Status), Scenario: row.ScenarioName, TargetSystem: row.TargetSystem,
			Site: i18n.Pick(l, row.SiteName, row.SiteNameEn), Location: row.Location,
			System: i18n.Pick(l, row.SystemName, row.SystemNameEn), Contractor: i18n.Pick(l, row.ContractorName, row.ContractorNameEn),
			Evaluator: row.EvaluatorName, TicketNo: row.TicketNo, AssetCode: row.AssetCode,
			Parties: strings.Join(row.Parties, "، "), Services: row.Services, Note: row.Note, Repeat: int(row.RepeatNo),
			Day: row.Day, Reported: row.ReportedAt, Response: t.Response, Repair: t.Repair, Total: t.Total,
			NoShow: row.NoShow, Score: row.Score, Passed: row.Passed, Results: byDrill[row.ID],
		}
	}
	book, err := excel.DrillsWorkbook(l, items)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.sendWorkbook(w, r, book, "Kidana-Drills_"+time.Now().Format(time.DateOnly)+".xlsx")
}

// ---------------------------------------------------------------- new / plan

func (s *Server) drillNewData(ctx context.Context, v views.DrillNewValues, errs map[string]string) (views.DrillNewData, error) {
	d := views.DrillNewData{V: v, Errors: errs, CanPlan: appctx.CanEdit(ctx)}
	lk, err := s.lookupOptions(ctx, true)
	if err != nil {
		return d, err
	}
	d.Sites, d.Systems, d.Contractors = lk.Sites, lk.Systems, lk.Contractors
	scs, err := s.q.ListDrillScenarios(ctx)
	if err != nil {
		return d, err
	}
	for _, sc := range scs {
		if sc.Active && sc.Criteria > 0 {
			label := sc.Name
			if sc.TargetSystem != "" {
				label = sc.TargetSystem + " — " + sc.Name
			}
			d.Scenarios = append(d.Scenarios, views.Option{Value: idStr(sc.ID), Label: label})
		}
	}
	if d.CanPlan {
		evs, err := s.q.ListDrillEvaluators(ctx)
		if err != nil {
			return d, err
		}
		for _, e := range evs {
			d.Evaluators = append(d.Evaluators, views.Option{Value: idStr(e.ID), Label: e.Name})
		}
	}
	return d, nil
}

func (s *Server) drillNew(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	v := views.DrillNewValues{Scenario: q.Get("scenario"), Site: q.Get("site"), Contractor: q.Get("contractor")}
	// Started from a خطة: its fields are filled in and the run counts for it.
	if id, err := strconv.ParseInt(q.Get("plan"), 10, 64); err == nil {
		if p, err := s.q.GetDrillPlan(r.Context(), id); err == nil {
			v = planDrillValues(p)
		}
	}
	d, err := s.drillNewData(r.Context(), v, nil)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.DrillNew(d))
}

func (s *Server) drillCreate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	f := newForm(r)
	v := views.DrillNewValues{
		Scenario: f.Str("scenario_id"), Site: f.Str("site_id"), Location: f.Str("location"), System: f.Str("system_id"),
		Contractor: f.Str("contractor_id"), Consultant: f.Str("consultant"), Evaluator: f.Str("evaluator_id"),
		PlannedOn: f.Str("planned_on"), Plan: f.Str("plan_id"),
	}
	planID := f.OptID("plan_id")
	if planID != nil {
		p, err := s.q.GetDrillPlan(ctx, *planID)
		if err != nil {
			planID, v.Plan = nil, ""
		} else {
			v.PlanLabel = planLabel(p)
		}
	}
	contractorID, contractorOther := readDrillContractor(f)
	v.ContractorOther = contractorOther
	scenarioID := f.ReqID("scenario_id", appctx.T(ctx, "السيناريو"))
	siteID := f.ReqID("site_id", appctx.T(ctx, "الموقع"))
	f.MaxLen("location", 120)
	f.MaxLen("consultant", 120)
	plannedOn := f.OptDate("planned_on")
	evaluator := f.OptID("evaluator_id")
	status := gen.DrillStatusDraft
	var plannedBy *int64
	if appctx.CanEdit(ctx) && (plannedOn != nil || evaluator != nil) {
		status, plannedBy = gen.DrillStatusPlanned, currentUserID(ctx)
		if evaluator == nil {
			f.Errors["evaluator_id"] = appctx.T(ctx, "اختر المقيّم")
		}
		if plannedOn == nil && f.Errors["planned_on"] == "" {
			f.Errors["planned_on"] = appctx.T(ctx, "اختر التاريخ")
		}
	} else {
		evaluator, plannedOn = currentUserID(ctx), nil
	}
	var planWarn []string
	if f.Valid() {
		if crit, err := s.q.ListDrillCriteria(ctx, scenarioID); err != nil || len(crit) == 0 {
			f.Errors["scenario_id"] = appctx.T(ctx, "هذا السيناريو بلا معايير. أكمله من مكتبة السيناريوهات.")
		}
	}
	if f.Valid() {
		sc, err := s.q.GetDrillScenario(ctx, scenarioID)
		if err != nil {
			s.dbError(w, r, err)
			return
		}
		day := dates.Today()
		if status == gen.DrillStatusPlanned {
			day = *plannedOn
		}
		blocks, _, err := s.drillUtilityState(ctx, scenarioNeed(sc), siteID, day)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		switch {
		case len(blocks) > 0 && status == gen.DrillStatusPlanned:
			planWarn = blocks // planned before the service: saved, with a warning
		case len(blocks) > 0:
			f.Errors["scenario_id"] = blocks[0]
		}
	}
	if !f.Valid() {
		d, err := s.drillNewData(ctx, v, f.Errors)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		s.render(w, r, http.StatusUnprocessableEntity, views.DrillNew(d))
		return
	}
	var id int64
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		id, err = q.CreateDrill(ctx, gen.CreateDrillParams{
			ScenarioID: scenarioID, SiteID: siteID, Location: v.Location, SystemID: f.OptID("system_id"),
			ContractorID: contractorID, ContractorOther: contractorOther, Consultant: v.Consultant, Status: status,
			EvaluatorID: evaluator, PlannedBy: plannedBy, PlannedOn: plannedOn, CreatedBy: currentUserID(ctx), PlanID: planID,
		})
		if err != nil {
			return err
		}
		if err := q.CopyDrillCriteria(ctx, gen.CopyDrillCriteriaParams{DrillID: id, ScenarioID: scenarioID}); err != nil {
			return err
		}
		if status == gen.DrillStatusDraft {
			rules, err := s.utilityRules(ctx)
			if err != nil {
				return err
			}
			if sv := domain.ServicesOn(siteID, dates.Today(), rules); sv != "" {
				if err := q.SetDrillServicesIfEmpty(ctx, gen.SetDrillServicesIfEmptyParams{ID: id, Services: sv}); err != nil {
					return err
				}
			}
		}
		s.audit(ctx, q, "drill", id, "created", map[string]any{"scenario": scenarioID, "site": siteID, "status": status})
		if status == gen.DrillStatusPlanned {
			d, err := q.GetDrill(ctx, id)
			if err != nil {
				return err
			}
			s.notify(ctx, q, []int64{*evaluator}, note{
				kind: notifyDrillPlanned, link: "/drills/" + idStr(id), dedupe: "drill:" + idStr(id),
				params: map[string]string{"scenario": d.ScenarioName, "site": d.SiteName, "date": dates.DMY(*plannedOn)},
			})
		}
		return nil
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if status == gen.DrillStatusPlanned {
		if len(planWarn) > 0 {
			s.flash(ctx, appctx.T(ctx, "تم تخطيط الفرضية وتنبيه المقيّم، لكن موعدها قبل توفر الخدمة: ")+planWarn[0], "warn")
		} else {
			s.flash(ctx, appctx.T(ctx, "تم تخطيط الفرضية وتنبيه المقيّم"), "ok")
		}
	}
	http.Redirect(w, r, "/drills/"+idStr(id), http.StatusSeeOther)
}

// drillRepeat starts the same scenario again at the same place.
func (s *Server) drillRepeat(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	d, ok := s.drillFor(w, r)
	if !ok {
		return
	}
	var id int64
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		id, err = q.CreateDrill(ctx, gen.CreateDrillParams{
			ScenarioID: d.ScenarioID, SiteID: d.SiteID, Location: d.Location, SystemID: d.SystemID,
			ContractorID: d.ContractorID, ContractorOther: d.ContractorOther, Consultant: d.Consultant, Status: gen.DrillStatusDraft,
			EvaluatorID: currentUserID(ctx), CreatedBy: currentUserID(ctx), PlanID: d.PlanID,
		})
		if err != nil {
			return err
		}
		if err := q.CopyDrillCriteria(ctx, gen.CopyDrillCriteriaParams{DrillID: id, ScenarioID: d.ScenarioID}); err != nil {
			return err
		}
		s.audit(ctx, q, "drill", id, "created", map[string]any{"repeat_of": d.Ref})
		return nil
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/drills/"+idStr(id), http.StatusSeeOther)
}

// ---------------------------------------------------------------- filling in

// clientNow is the device's clock when sent and plausible (a tap saved
// offline keeps the moment it was made), else the server's.
func clientNow(r *http.Request) time.Time {
	now := time.Now()
	if ms, err := strconv.ParseInt(r.FormValue("now_ms"), 10, 64); err == nil && ms > 0 {
		t := time.UnixMilli(ms)
		if d := now.Sub(t); d > -2*time.Minute && d < 7*24*time.Hour {
			return t
		}
	}
	return now
}

// drillTimes stamps a moment ("stamp") or applies corrections typed in the
// datetime fields, then re-renders the clock card.
func (s *Server) drillTimes(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	d, ok := s.openDrill(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	errs := map[string]string{}
	if r.PostFormValue("mode") == "durations" {
		day, err := time.ParseInLocation(time.DateOnly, r.PostFormValue("reported_day"), dates.Riyadh)
		if err != nil {
			errs["reported_day"] = appctx.T(ctx, "اختر تاريخ رفع البلاغ")
		} else {
			in := domain.DrillClock{Day: day, Clock: r.PostFormValue("reported_clock")}
			if !d.NoShow {
				in.Response, in.Repair = r.PostFormValue("response"), r.PostFormValue("repair")
			}
			rep, arr, res, cerrs := domain.ComposeDrillTimes(in, dates.Riyadh)
			for k, msg := range cerrs {
				errs[k] = appctx.T(ctx, msg)
			}
			if rep != nil && rep.After(time.Now().Add(5*time.Minute)) {
				errs["reported_clock"] = appctx.T(ctx, "وقت رفع البلاغ في المستقبل")
			}
			if len(errs) == 0 {
				d.ReportedAt, d.ArrivedAt, d.RestoredAt = rep, arr, res
			}
		}
	}
	times := map[string]**time.Time{"reported_at": &d.ReportedAt, "arrived_at": &d.ArrivedAt, "restored_at": &d.RestoredAt}
	for name, at := range times {
		if _, sent := r.PostForm[name]; !sent {
			continue
		}
		v := strings.TrimSpace(r.PostFormValue(name))
		if v == "" {
			*at = nil
			continue
		}
		t, err := time.ParseInLocation(localDateTime, v, dates.Riyadh)
		if err != nil {
			errs[name] = appctx.T(ctx, "وقت غير صالح")
			continue
		}
		if *at == nil || (*at).In(dates.Riyadh).Format(localDateTime) != v { // unchanged minute: keep the seconds
			*at = &t
		}
	}
	now := clientNow(r)
	switch r.PostFormValue("stamp") {
	case "reported":
		if d.ReportedAt == nil {
			d.ReportedAt = &now
		}
	case "arrived":
		if d.ArrivedAt == nil && d.ReportedAt != nil && !d.NoShow {
			d.ArrivedAt = &now
		}
	case "restored":
		if d.RestoredAt == nil && d.ArrivedAt != nil && !d.NoShow {
			d.RestoredAt = &now
		}
	}
	if d.NoShow {
		d.ArrivedAt, d.RestoredAt = nil, nil
	}
	if d.ReportedAt != nil && d.ArrivedAt != nil && d.ArrivedAt.Before(*d.ReportedAt) {
		errs["arrived_at"] = appctx.T(ctx, "وقت الوصول قبل وقت البلاغ")
	}
	if d.ArrivedAt != nil && d.RestoredAt != nil && d.RestoredAt.Before(*d.ArrivedAt) {
		errs["restored_at"] = appctx.T(ctx, "وقت عودة الخدمة قبل وقت الوصول")
	}
	if d.ArrivedAt == nil && d.RestoredAt != nil {
		errs["restored_at"] = appctx.T(ctx, "سجّل وقت الوصول أولاً")
	}
	if len(errs) == 0 {
		if err := s.q.UpdateDrillTimes(ctx, gen.UpdateDrillTimesParams{
			ID: d.ID, ReportedAt: d.ReportedAt, ArrivedAt: d.ArrivedAt, RestoredAt: d.RestoredAt, NoShow: d.NoShow,
		}); err != nil {
			s.serverError(w, r, err)
			return
		}
	} else if fresh, err := s.q.GetDrill(ctx, d.ID); err == nil {
		d = fresh // show what is saved, with the problem
	}
	v, err := s.loadDrill(ctx, d)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	v.Errors, v.Editable, v.Today = errs, true, dates.Today()
	s.render(w, r, http.StatusOK, views.DrillTimesCard(v))
}

func (s *Server) drillResult(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	d, ok := s.openDrill(w, r)
	if !ok {
		return
	}
	pos, err := strconv.Atoi(r.PathValue("pos"))
	if err != nil || pos < 1 || pos > domain.MaxDrillCriteria {
		s.notFound(w, r)
		return
	}
	f := newForm(r)
	var result *gen.DrillOutcome
	if v := gen.DrillOutcome(f.Str("result")); v.Valid() {
		result = &v
	}
	reason := f.Str("reason")
	if result == nil || *result != gen.DrillOutcomeFail || !slices.Contains(domain.DrillReasonOrder, reason) {
		reason = ""
	}
	if result != nil && !(*result).Valid() {
		result = nil
	}
	if err := s.q.SetDrillResult(ctx, gen.SetDrillResultParams{
		DrillID: d.ID, Pos: int32(pos), Result: result, Reason: reason, Note: clip(f.Str("note"), 500), //nolint:gosec // 1..40
	}); err != nil {
		s.serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) drillDetails(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	d, ok := s.openDrill(w, r)
	if !ok {
		return
	}
	f := newForm(r)
	_ = r.ParseForm()
	parties := r.PostForm["parties"]
	parties = append(parties, strings.FieldsFunc(f.Str("parties_other"), func(c rune) bool { return c == ',' || c == '،' })...)
	services := f.Str("services")
	if !slices.Contains(domain.DrillServiceOrder, services) {
		services = ""
	}
	contractorID, contractorOther := readDrillContractor(f)
	if err := s.q.UpdateDrillDetails(ctx, gen.UpdateDrillDetailsParams{
		ID: d.ID, Location: clip(f.Str("location"), 120), TicketNo: clip(f.Str("ticket_no"), 40),
		AssetCode: domain.ExtractTagNumber(f.Str("asset_code")), Parties: domain.CleanParties(parties), Services: services,
		Consultant: clip(f.Str("consultant"), 120), ContractorID: contractorID, ContractorOther: contractorOther, Note: clip(f.Str("note"), 2000),
	}); err != nil {
		s.dbError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// readDrillContractor reads the contractor choice: one in the system, or
// «من خارج النظام» with its name (never on a scorecard).
func readDrillContractor(f *form) (*int64, string) {
	if f.Str("contractor_id") == domain.OtherKey {
		if name := clip(strings.Join(strings.Fields(f.Str("contractor_other")), " "), 120); name != "" {
			return nil, name
		}
		f.Errors["contractor_other"] = appctx.T(f.r.Context(), "اكتب اسم المقاول")
		return nil, ""
	}
	return f.OptID("contractor_id"), ""
}

func (s *Server) drillNoShow(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	d, ok := s.openDrill(w, r)
	if !ok {
		return
	}
	if d.ReportedAt == nil {
		s.flash(ctx, appctx.T(ctx, "سجّل وقت رفع البلاغ أولاً"), "warn")
		http.Redirect(w, r, "/drills/"+idStr(d.ID), http.StatusSeeOther)
		return
	}
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.UpdateDrillTimes(ctx, gen.UpdateDrillTimesParams{ID: d.ID, ReportedAt: d.ReportedAt, NoShow: true}); err != nil {
			return err
		}
		if err := q.FailAllDrillResults(ctx, d.ID); err != nil {
			return err
		}
		s.audit(ctx, q, "drill", d.ID, "no_show", nil)
		return nil
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/drills/"+idStr(d.ID)+"#drill-times", http.StatusSeeOther)
}

func (s *Server) drillNoShowUndo(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	d, ok := s.openDrill(w, r)
	if !ok {
		return
	}
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.UpdateDrillTimes(ctx, gen.UpdateDrillTimesParams{ID: d.ID, ReportedAt: d.ReportedAt, NoShow: false}); err != nil {
			return err
		}
		return q.ResetNoShowResults(ctx, d.ID)
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/drills/"+idStr(d.ID)+"#drill-times", http.StatusSeeOther)
}

func (s *Server) drillSubmit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	d, ok := s.openDrill(w, r)
	if !ok {
		return
	}
	results, err := s.q.ListDrillResults(ctx, d.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	photos, err := s.q.ListAttachmentsByDrill(ctx, &d.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	hasPhoto := map[int32]bool{}
	for _, p := range photos {
		if p.DrillPos != nil {
			hasPhoto[*p.DrillPos] = true
		}
	}
	in := domain.DrillSubmit{Reported: d.ReportedAt, Arrived: d.ArrivedAt, Restored: d.RestoredAt, NoShow: d.NoShow}
	for _, rs := range results {
		a := domain.DrillAnswer{Reason: rs.Reason, Note: rs.Note, HasPhoto: hasPhoto[rs.Pos]}
		if rs.Result != nil {
			a.Result = string(*rs.Result)
		}
		in.Answers = append(in.Answers, a)
	}
	errs := domain.ValidateDrill(in)
	for k, msg := range errs {
		errs[k] = appctx.T(ctx, msg)
	}
	if msg, ok := errs[""]; ok {
		delete(errs, "")
		errs["criteria"] = msg
	}
	// A service the scenario needs wasn't there yet on the day of the run.
	blocks, _, err := s.drillUtilityState(ctx, drillNeed(d), d.SiteID, drillDay(d))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if len(blocks) > 0 {
		errs["utility"] = blocks[0]
	}
	if len(errs) > 0 {
		s.renderDrill(w, r, http.StatusUnprocessableEntity, d, errs)
		return
	}
	score, passed := drillScoreOf(results, d.PassMark)
	_ = r.ParseForm()
	lat, lng, acc, _ := geoFields(r)
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.SubmitDrill(ctx, gen.SubmitDrillParams{ID: d.ID, Score: score, Passed: passed, Lat: lat, Lng: lng, Accuracy: acc}); err != nil {
			return err
		}
		s.audit(ctx, q, "drill", d.ID, "submitted", map[string]any{"score": score, "no_show": d.NoShow})
		return nil
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	msg := appctx.Tf(ctx, "أُرسلت الفرضية %s", d.Ref)
	if score != nil {
		msg += " · " + domain.Fmt1(*score) + "%"
	}
	s.flash(ctx, msg, "ok")
	http.Redirect(w, r, "/drills/"+idStr(d.ID), http.StatusSeeOther)
}

func (s *Server) drillReopen(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	d, ok := s.drillFor(w, r)
	if !ok {
		return
	}
	if d.Status != gen.DrillStatusSubmitted ||
		!domain.CanReopenDrill(appctx.IsAdmin(ctx), isMine(ctx, d.EvaluatorID, d.CreatedBy), d.SubmittedAt, time.Now()) {
		s.badRequest(w, r, appctx.T(ctx, "يمكن للمقيّم إعادة فتح فرضيته خلال 24 ساعة من إرسالها فقط. بعدها يعيد فتحها مدير النظام."))
		return
	}
	if err := s.q.ReopenDrill(ctx, d.ID); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.audit(ctx, s.q, "drill", d.ID, "reopened", nil)
	s.flash(ctx, appctx.T(ctx, "أُعيد فتح الفرضية"), "ok")
	http.Redirect(w, r, "/drills/"+idStr(d.ID), http.StatusSeeOther)
}

func (s *Server) drillDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	d, ok := s.drillFor(w, r)
	if !ok {
		return
	}
	if !appctx.IsAdmin(ctx) && (d.Status == gen.DrillStatusSubmitted || !isMine(ctx, d.CreatedBy)) {
		s.forbidden(w, r)
		return
	}
	photos, err := s.q.ListAttachmentsByDrill(ctx, &d.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if err := s.q.DeleteDrill(ctx, d.ID); err != nil {
		s.serverError(w, r, err)
		return
	}
	for _, p := range photos {
		_ = s.store.Delete(ctx, p.StorageKey)
	}
	s.audit(ctx, s.q, "drill", d.ID, "deleted", map[string]any{"ref": d.Ref})
	s.flash(ctx, appctx.Tf(ctx, "حُذفت الفرضية %s", d.Ref), "ok")
	http.Redirect(w, r, "/drills/mine", http.StatusSeeOther)
}

// ---------------------------------------------------------------- photos

func (s *Server) drillPhotoUpload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	d, ok := s.openDrill(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUploadBytes+1<<20)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		s.badRequest(w, r, appctx.T(ctx, "الملف كبير جداً أو غير صالح"))
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	pos, _ := strconv.Atoi(r.FormValue("pos"))
	phase := r.FormValue("phase")
	if pos != 0 || (phase != "before" && phase != "after") {
		phase = ""
	}
	file, hdr, err := r.FormFile("photo")
	if err != nil {
		s.badRequest(w, r, appctx.T(ctx, "لم يتم اختيار صورة"))
		return
	}
	defer func() { _ = file.Close() }()
	key, size, ctype, err := s.store.Save(ctx, file)
	switch {
	case errors.Is(err, storage.ErrUnsupportedType):
		toast(w, appctx.T(ctx, "الملف ليس صورة مدعومة (JPG أو PNG أو WEBP)"), "warn")
	case err != nil:
		toast(w, appctx.T(ctx, "تعذّر رفع الصورة: ")+err.Error(), "warn")
	default:
		name := filepath.Base(hdr.Filename)
		if len(name) > 200 {
			name = name[:200]
		}
		var dpos *int32
		if pos >= 1 && pos <= domain.MaxDrillCriteria {
			p := int32(pos) //nolint:gosec // 1..40
			dpos = &p
		}
		lat, lng, acc, at := geoFields(r)
		a, err := s.q.CreateAttachment(ctx, gen.CreateAttachmentParams{Kind: "photo", Purpose: "drill",
			DrillID: &d.ID, DrillPos: dpos, StorageKey: key, Filename: name, ContentType: ctype, SizeBytes: size,
			UploadedBy: currentUserID(ctx), Lat: lat, Lng: lng, Accuracy: acc, CapturedAt: at, Phase: phase,
		})
		if err != nil {
			_ = s.store.Delete(ctx, key)
			s.serverError(w, r, err)
			return
		}
		s.audit(ctx, s.q, "attachment", a.ID, "uploaded", map[string]any{"drill": d.ID})
	}
	s.renderDrillPhotos(w, r, d.ID, pos, phase)
}

func (s *Server) drillPhotoDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	d, ok := s.openDrill(w, r)
	if !ok {
		return
	}
	aid, ok := pathID(r, "aid")
	if !ok {
		s.notFound(w, r)
		return
	}
	a, err := s.q.GetAttachment(ctx, aid)
	if err != nil || a.DrillID == nil || *a.DrillID != d.ID {
		s.notFound(w, r)
		return
	}
	if err := s.q.DeleteAttachment(ctx, aid); err != nil {
		s.serverError(w, r, err)
		return
	}
	_ = s.store.Delete(ctx, a.StorageKey)
	s.audit(ctx, s.q, "attachment", aid, "deleted", map[string]any{"drill": d.ID})
	pos := 0
	if a.DrillPos != nil {
		pos = int(*a.DrillPos)
	}
	phase := a.Phase
	if pos == 0 && phase == "" {
		phase = "after" // photos from before the split show with "after"
	}
	s.renderDrillPhotos(w, r, d.ID, pos, phase)
}

func (s *Server) renderDrillPhotos(w http.ResponseWriter, r *http.Request, drillID int64, pos int, phase string) {
	all, err := s.q.ListAttachmentsByDrill(r.Context(), &drillID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	v := views.DrillShowData{Photos: all}
	photos := v.PhotosAt(pos)
	if pos == 0 {
		photos = v.PhotosPhase(phase)
	}
	s.render(w, r, http.StatusOK, views.DrillPhotos(drillID, pos, phase, photos, true))
}

// ---------------------------------------------------------------- scenario library (admin)

func (s *Server) drillScenarios(w http.ResponseWriter, r *http.Request) {
	rows, err := s.q.ListDrillScenarios(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	prog, err := s.q.ScenarioPlanProgress(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	byScenario := map[int64]domain.PlanProgress{}
	for _, p := range prog {
		byScenario[p.ScenarioID] = domain.PlanProgress{Done: int(p.Done), Target: int(p.Target)}
	}
	s.render(w, r, http.StatusOK, views.DrillScenarios(rows, byScenario))
}

func (s *Server) scenarioForm(w http.ResponseWriter, r *http.Request, status int, d views.ScenarioFormData) {
	lk, err := s.lookupOptions(r.Context(), false)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	d.Systems = lk.Systems
	s.render(w, r, status, views.DrillScenarioForm(d))
}

func (s *Server) drillScenarioNew(w http.ResponseWriter, r *http.Request) {
	s.scenarioForm(w, r, http.StatusOK, views.ScenarioFormData{V: views.ScenarioValues{Active: true}})
}

func (s *Server) drillScenarioEdit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	sc, err := s.q.GetDrillScenario(ctx, id)
	if err != nil {
		s.dbError(w, r, err)
		return
	}
	crit, err := s.q.ListDrillCriteria(ctx, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	v := views.ScenarioValues{
		Name: sc.Name, TargetSystem: sc.TargetSystem, Description: sc.Description, Method: sc.Method,
		MeasureMethod: sc.MeasureMethod, Mitigation: sc.Mitigation, Active: sc.Active, PassMark: domain.Fmt2(sc.PassMark),
		NeedsPower: sc.NeedsPower, NeedsWater: sc.NeedsWater, WaterPoint: sc.WaterPoint,
	}
	for _, c := range crit {
		if !c.Active {
			continue
		}
		v.Crits = append(v.Crits, domain.CriterionInput{
			ID: c.ID, Label: c.Label, Expected: c.Expected, Guidance: c.Guidance, Weight: c.Weight, WeightText: domain.Fmt2(c.Weight),
		})
	}
	if sc.SystemID != nil {
		v.System = idStr(*sc.SystemID)
	}
	if sc.TargetResponseMin != nil {
		v.TargetMin = strconv.Itoa(int(*sc.TargetResponseMin))
	}
	runs := 0
	if ids, err := s.q.ListSubmittedDrillIDs(ctx, id); err == nil {
		runs = len(ids)
	}
	s.scenarioForm(w, r, http.StatusOK, views.ScenarioFormData{ID: id, V: v, Runs: runs})
}

// readCriteriaCards reads the editor's معيار cards (parallel crit_* fields).
func readCriteriaCards(r *http.Request) []domain.CriterionInput {
	_ = r.ParseForm()
	labels := r.PostForm["crit_label"]
	field := func(name string, i int) string {
		vs := r.PostForm[name]
		if i < len(vs) {
			return strings.TrimSpace(vs[i])
		}
		return ""
	}
	var out []domain.CriterionInput
	for i := range labels {
		c := domain.CriterionInput{
			Label: strings.Join(strings.Fields(labels[i]), " "), Expected: field("crit_expected", i), Guidance: field("crit_guidance", i),
			WeightText: domain.ASCIIDigits(field("crit_weight", i)),
		}
		if c.Label == "" && c.Expected == "" && c.Guidance == "" && c.WeightText == "" {
			continue // an empty card added by mistake
		}
		if id, err := strconv.ParseInt(field("crit_id", i), 10, 64); err == nil {
			c.ID = id
		}
		w, err := strconv.ParseFloat(strings.ReplaceAll(c.WeightText, "\u066b", "."), 64)
		if err != nil {
			w = -1
		}
		c.Weight = w
		out = append(out, c)
	}
	return out
}

func (s *Server) drillScenarioSave(w http.ResponseWriter, r *http.Request) {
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
	v := views.ScenarioValues{
		Name: f.Required("name", appctx.T(ctx, "نوع العطل")), TargetSystem: f.Str("target_system"), System: f.Str("system_id"),
		Description: f.Str("description"), Method: f.Str("method"), MeasureMethod: f.Str("measure_method"), Mitigation: f.Str("mitigation"),
		TargetMin: domain.ASCIIDigits(f.Str("target_response_min")), Active: id == 0 || f.Bool("active"),
		PassMark: domain.ASCIIDigits(f.Str("pass_mark")), Crits: readCriteriaCards(r),
		NeedsPower: f.Bool("needs_power"), NeedsWater: f.Bool("needs_water"), WaterPoint: f.Str("water_point"),
	}
	f.MaxLen("name", 120)
	f.MaxLen("target_system", 80)
	for _, k := range []string{"description", "method", "measure_method", "mitigation"} {
		f.MaxLen(k, 4000)
	}
	var target *int32
	if v.TargetMin != "" {
		n, err := strconv.Atoi(v.TargetMin)
		if err != nil || n < 1 || n > 1440 {
			f.Errors["target_response_min"] = appctx.T(ctx, "اكتب عدد دقائق من 1 إلى 1440")
		} else {
			t := int32(n) //nolint:gosec // 1..1440
			target = &t
		}
	}
	passMark, err := strconv.ParseFloat(v.PassMark, 64)
	if err != nil {
		passMark = 0
	}
	cerrs, total := domain.ValidateScenarioCriteria(v.Crits, passMark)
	for k, msg := range cerrs {
		if k == "weights" {
			f.Errors["criteria"] = appctx.Tf(ctx, "مجموع الأوزان يجب أن يكون 100%% (الآن %s%%). اضغط «توزيع بالتساوي» أو عدّل الأوزان.", domain.Fmt2(total))
			continue
		}
		f.Errors[k] = appctx.T(ctx, msg)
	}
	runs := 0
	if id != 0 {
		if ids, err := s.q.ListSubmittedDrillIDs(ctx, id); err == nil {
			runs = len(ids)
		}
	}
	if !f.Valid() {
		s.scenarioForm(w, r, http.StatusUnprocessableEntity, views.ScenarioFormData{ID: id, V: v, Runs: runs, Errors: f.Errors})
		return
	}
	recalculated := 0
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		if id == 0 {
			id, err = q.CreateDrillScenario(ctx, gen.CreateDrillScenarioParams{
				Name: v.Name, TargetSystem: v.TargetSystem, SystemID: f.OptID("system_id"), Description: v.Description,
				Method: v.Method, Mitigation: v.Mitigation, TargetResponseMin: target, PassMark: passMark, MeasureMethod: v.MeasureMethod,
			})
		} else {
			err = q.UpdateDrillScenario(ctx, gen.UpdateDrillScenarioParams{
				ID: id, Name: v.Name, TargetSystem: v.TargetSystem, SystemID: f.OptID("system_id"), Description: v.Description,
				Method: v.Method, Mitigation: v.Mitigation, TargetResponseMin: target, Active: v.Active,
				PassMark: passMark, MeasureMethod: v.MeasureMethod,
			})
		}
		if err != nil {
			return err
		}
		if err := saveScenarioCriteria(ctx, q, id, v.Crits); err != nil {
			return err
		}
		point := v.WaterPoint
		if !v.NeedsWater || !slices.Contains(domain.WaterPointOrder, point) {
			point = ""
		}
		if err := q.SetScenarioNeeds(ctx, gen.SetScenarioNeedsParams{ID: id, NeedsPower: v.NeedsPower, NeedsWater: v.NeedsWater, WaterPoint: point}); err != nil {
			return err
		}
		if recalculated, err = recalcScenarioDrills(ctx, q, id, passMark); err != nil {
			return err
		}
		s.audit(ctx, q, "drill_scenario", id, "saved", map[string]any{
			"name": v.Name, "criteria": len(v.Crits), "pass_mark": passMark, "recalculated": recalculated,
		})
		return nil
	})
	if isUniqueViolation(err) {
		s.scenarioForm(w, r, http.StatusUnprocessableEntity, views.ScenarioFormData{ID: id, V: v, Runs: runs,
			Errors: map[string]string{"name": appctx.T(ctx, "يوجد سيناريو بهذا الاسم")}})
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	msg := appctx.T(ctx, "تم حفظ السيناريو")
	if recalculated > 0 {
		msg += " · " + appctx.Tf(ctx, "أعيد احتساب %s", domain.CountIn(appctx.Lang(ctx), recalculated, domain.NounDrill))
	}
	s.flash(ctx, msg, "ok")
	http.Redirect(w, r, "/drill-scenarios", http.StatusSeeOther)
}

// saveScenarioCriteria updates the criteria in place: cards keep their ids
// (so past runs keep pointing at them), new cards are added, and a removed
// criterion is deleted if no run used it, else retired.
func saveScenarioCriteria(ctx context.Context, q *gen.Queries, scenarioID int64, cards []domain.CriterionInput) error {
	cur, err := q.ListDrillCriteria(ctx, scenarioID)
	if err != nil {
		return err
	}
	keep := map[int64]bool{}
	for i, c := range cards {
		pos := int32(i + 1) //nolint:gosec // ≤ 40
		if c.ID != 0 {
			n, err := q.UpdateDrillCriterion(ctx, gen.UpdateDrillCriterionParams{
				ID: c.ID, ScenarioID: scenarioID, Pos: pos, Label: c.Label, Expected: c.Expected, Guidance: c.Guidance, Weight: c.Weight,
			})
			if err != nil {
				return err
			}
			if n == 1 {
				keep[c.ID] = true
				continue
			}
		}
		nid, err := q.AddDrillCriterion(ctx, gen.AddDrillCriterionParams{
			ScenarioID: scenarioID, Pos: pos, Label: c.Label, Expected: c.Expected, Guidance: c.Guidance, Weight: c.Weight,
		})
		if err != nil {
			return err
		}
		keep[nid] = true
	}
	retired := int32(1000) //nolint:gosec // retired criteria sit after the active ones
	for _, c := range cur {
		if keep[c.ID] {
			continue
		}
		if err := q.DeleteUnusedDrillCriterion(ctx, c.ID); err != nil {
			return err
		}
		retired++
		if err := q.RemoveDrillCriterion(ctx, gen.RemoveDrillCriterionParams{ID: c.ID, RetiredPos: retired}); err != nil {
			return err
		}
	}
	return nil
}

// drillDay is the day a run takes place: when the report was raised, else
// its planned day, else today (Riyadh).
func drillDay(d gen.GetDrillRow) time.Time {
	switch {
	case d.ReportedAt != nil:
		y, m, dd := d.ReportedAt.In(dates.Riyadh).Date()
		return time.Date(y, m, dd, 0, 0, 0, 0, time.UTC)
	case d.PlannedOn != nil:
		return *d.PlannedOn
	}
	return dates.Today()
}
