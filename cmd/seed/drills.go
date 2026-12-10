package main

import (
	"context"
	"fmt"
	"time"

	"github.com/HZamzami/kidana-quality/internal/dates"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
	"github.com/HZamzami/kidana-quality/internal/domain"
)

// drills seeds الفرضيات: a seasonal evaluator (frd1, active until two
// months from now), about 40 submitted فرضيات over the last 60 days, a few
// planned ones and one in progress.
func (s *seeder) drills(ctx context.Context) error {
	until := s.today.AddDate(0, 2, 0)
	frd, err := s.q.CreateUser(ctx, gen.CreateUserParams{
		Email: "frd1@" + demoDomain, Name: "مازن الحارثي", Role: gen.UserRoleDrillEvaluator, PasswordHash: s.hash, ActiveUntil: &until,
	})
	if err != nil {
		return err
	}
	scenarios, err := s.q.ListDrillScenarios(ctx)
	if err != nil {
		return err
	}
	if len(scenarios) == 0 {
		return nil
	}
	evaluators := []int64{frd.ID, frd.ID, s.inspectors[0], s.inspectors[1]}
	reasons := []string{"not_started", "late", "no_tools", "no_tools", "no_ppe", "poor_work"}
	create := func(sc gen.ListDrillScenariosRow, site lookup, c contractor, ev int64, status gen.DrillStatus, planned *time.Time) (int64, error) {
		var plannedBy *int64
		if status == gen.DrillStatusPlanned {
			plannedBy = &s.admin.ID
		}
		id, err := s.q.CreateDrill(ctx, gen.CreateDrillParams{
			ScenarioID: sc.ID, SiteID: site.ID, Location: fmt.Sprintf("مخيم %d", 1+s.rng.IntN(60)), ContractorID: &c.ID,
			Status: status, EvaluatorID: &ev, PlannedBy: plannedBy, PlannedOn: planned, CreatedBy: &ev,
		})
		if err != nil {
			return 0, err
		}
		return id, s.q.CopyDrillCriteria(ctx, gen.CopyDrillCriteriaParams{DrillID: id, ScenarioID: sc.ID})
	}

	for i := range 40 {
		sc := scenarios[s.rng.IntN(len(scenarios))]
		c := s.contractors[s.rng.IntN(len(s.contractors))]
		ev := evaluators[s.rng.IntN(len(evaluators))]
		id, err := create(sc, s.pick(s.sites), c, ev, gen.DrillStatusDraft, nil)
		if err != nil {
			return err
		}
		day := s.today.AddDate(0, 0, -60+i*60/40)
		reported := time.Date(day.Year(), day.Month(), day.Day(), 8+s.rng.IntN(12), s.rng.IntN(60), 0, 0, dates.Riyadh)
		noShow := s.chance((1 - c.Quality) * 0.7)
		var arrived, restored *time.Time
		results, err := s.q.ListDrillResults(ctx, id)
		if err != nil {
			return err
		}
		outcomes := make([]string, len(results))
		if noShow {
			if err := s.q.FailAllDrillResults(ctx, id); err != nil {
				return err
			}
			for i := range outcomes {
				outcomes[i] = domain.DrillFail
			}
		} else {
			a := reported.Add(time.Duration(4+s.rng.IntN(int(60*(1.1-c.Quality))+5)) * time.Minute)
			b := a.Add(time.Duration(10+s.rng.IntN(70)) * time.Minute)
			arrived, restored = &a, &b
			for j, r := range results {
				res, reason, note := domain.DrillPass, "", ""
				switch x := s.rng.Float64(); {
				case x < 0.08:
					res = domain.DrillNA
				case x > c.Quality+0.12:
					res, reason = domain.DrillFail, reasons[s.rng.IntN(len(reasons))]
				case x > c.Quality+0.02:
					res, note = domain.DrillPartial, partialNotes[s.rng.IntN(len(partialNotes))]
				}
				outcomes[j] = res
				out := gen.DrillOutcome(res)
				if err := s.q.SetDrillResult(ctx, gen.SetDrillResultParams{DrillID: id, Pos: r.Pos, Result: &out, Reason: reason, Note: note}); err != nil {
					return err
				}
			}
		}
		if err := s.q.UpdateDrillDetails(ctx, gen.UpdateDrillDetailsParams{
			ID: id, Location: fmt.Sprintf("مخيم %d", 1+s.rng.IntN(60)), TicketNo: fmt.Sprintf("%d", 880000+s.rng.IntN(9999)),
			Parties: []string{"إدارة المرافق"}, Services: domain.DrillServiceOrder[s.rng.IntN(len(domain.DrillServiceOrder))], ContractorID: &c.ID,
		}); err != nil {
			return err
		}
		var score *float64
		var passed *bool
		ans := make([]domain.WeightedAnswer, len(results))
		for j, r := range results {
			ans[j] = domain.WeightedAnswer{Result: outcomes[j], Weight: r.Weight, Retired: r.Retired}
		}
		if v := domain.DrillScoreWeighted(ans); v >= 0 {
			p := domain.DrillPassedAt(v, sc.PassMark)
			score, passed = &v, &p
		}
		if err := s.q.SubmitDrill(ctx, gen.SubmitDrillParams{ID: id, Score: score, Passed: passed}); err != nil {
			return err
		}
		done := reported.Add(2 * time.Hour)
		if _, err := s.tx.Exec(ctx, `UPDATE drills SET reported_at = $2, arrived_at = $3, restored_at = $4, no_show = $5,
			started_at = $2, submitted_at = $6, created_at = $2 WHERE id = $1`, id, reported, arrived, restored, noShow, done); err != nil {
			return err
		}
	}

	// A few runs on contractors from outside the system: they count in the
	// drill indicators but never in a scorecard.
	if _, err := s.tx.Exec(ctx, `UPDATE drills SET contractor_id = NULL,
			contractor_other = (ARRAY['مؤسسة الرواد للصيانة', 'شركة مسار للخدمات الفنية'])[1 + (id % 2)]
		WHERE id IN (SELECT id FROM drills WHERE status = 'submitted' ORDER BY id LIMIT 4 OFFSET 6)`); err != nil {
		return err
	}

	// Planned for the evaluator in the coming days (they get a notification).
	for i := range 3 {
		sc := scenarios[s.rng.IntN(len(scenarios))]
		site := s.pick(s.sites)
		on := s.today.AddDate(0, 0, 1+i*2)
		id, err := create(sc, site, s.contractors[s.rng.IntN(len(s.contractors))], frd.ID, gen.DrillStatusPlanned, &on)
		if err != nil {
			return err
		}
		s.note(ctx, frd.ID, "drill_planned", map[string]string{"scenario": sc.Name, "site": site.Name, "date": dates.DMY(on)}, fmt.Sprintf("/drills/%d", id))
	}
	// One under way: the contractor was told 12 minutes ago.
	id, err := create(scenarios[0], s.pick(s.sites), s.contractors[0], frd.ID, gen.DrillStatusDraft, nil)
	if err != nil {
		return err
	}
	if _, err = s.tx.Exec(ctx, `UPDATE drills SET reported_at = now() - interval '12 minutes', started_at = now() - interval '15 minutes' WHERE id = $1`, id); err != nil {
		return err
	}
	return s.drillPlans(ctx)
}

// drillPlans seeds خطط الفرضيات as the drill sheet would: one plan for each
// scenario and site already drilled (those runs count towards it), with a
// target of 2 to 4, plus a few not started yet.
func (s *seeder) drillPlans(ctx context.Context) error {
	rows, err := s.tx.Query(ctx, `SELECT d.scenario_id, d.site_id, min(d.contractor_id), sc.system_id, count(*) FILTER (WHERE d.status = 'submitted')
		FROM drills d JOIN drill_scenarios sc ON sc.id = d.scenario_id
		GROUP BY d.scenario_id, d.site_id, sc.system_id ORDER BY d.scenario_id, d.site_id`)
	if err != nil {
		return err
	}
	type pair struct {
		scenario, site int64
		contractor     *int64
		system         *int64
		done           int
	}
	var pairs []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.scenario, &p.site, &p.contractor, &p.system, &p.done); err != nil {
			return err
		}
		pairs = append(pairs, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	scenarios, err := s.q.ListDrillScenarios(ctx)
	if err != nil {
		return err
	}
	for i := range 4 { // not started yet
		sc := scenarios[(i*5)%len(scenarios)]
		c := s.contractors[s.rng.IntN(len(s.contractors))].ID
		pairs = append(pairs, pair{scenario: sc.ID, site: s.pick(s.sites).ID, contractor: &c, system: sc.SystemID})
	}
	seen := map[[2]int64]bool{}
	no := 0
	for _, p := range pairs {
		if seen[[2]int64{p.scenario, p.site}] {
			continue
		}
		seen[[2]int64{p.scenario, p.site}] = true
		no++
		target := max(2+s.rng.IntN(3), p.done-s.rng.IntN(2))
		if _, err := s.q.CreateDrillPlan(ctx, gen.CreateDrillPlanParams{
			PlanNo: int32(no), DrillType: "فرضية تشغيلية", OwnerSector: "العمليات", OwnerDepartment: "المرافق", //nolint:gosec // small
			SystemID: p.system, SiteID: &p.site, Location: "قسم " + []string{"أ", "ب", "ج", "د"}[s.rng.IntN(4)], ScenarioID: p.scenario,
			ContractorID: p.contractor, TargetRuns: int32(target), //nolint:gosec // ≤ 4 or done
		}); err != nil {
			return err
		}
	}
	if _, err = s.tx.Exec(ctx, `UPDATE drills d SET plan_id = p.id FROM drill_plans p WHERE p.scenario_id = d.scenario_id AND p.site_id = d.site_id`); err != nil {
		return err
	}
	// توفر الخدمات: power and most water are in; the mist water (فقيه) comes
	// in ten days, so mist scenarios show as waiting.
	_, err = s.tx.Exec(ctx, `UPDATE utility_availability SET available_from = CASE
			WHEN utility = 'water' AND water_point = 'mist' THEN $1::date + 10
			ELSE $1::date - 30 END,
		provider = CASE WHEN utility = 'power' AND provider = '' THEN 'الشركة السعودية للكهرباء' ELSE provider END`, s.today)
	return err
}

// partialNotes: what an evaluator writes for «تم جزئياً».
var partialNotes = []string{
	"وُضعت الحواجز دون لوحة تحذير",
	"حضر فني واحد بدلاً من اثنين",
	"أُعيدت الخدمة دون اختبار نهائي",
	"لم يُبلَّغ المشرف إلا بعد الانتهاء",
	"لبس الفني الخوذة دون القفازات العازلة",
}
