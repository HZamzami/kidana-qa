-- خطط الفرضيات. "done" counts submitted runs started from the plan.

-- name: ListDrillPlans :many
SELECT p.*, sc.name AS scenario_name, sc.target_system, sc.needs_power, sc.needs_water, sc.water_point,
       COALESCE(s.name, '')::text AS site_name, COALESCE(s.name_en, '')::text AS site_name_en,
       COALESCE(sy.name, '')::text AS system_name, COALESCE(sy.name_en, '')::text AS system_name_en,
       COALESCE(ct.name, NULLIF(p.contractor_other, ''), '')::text AS contractor_name, COALESCE(ct.name_en, '')::text AS contractor_name_en,
       (SELECT count(*) FROM drills d WHERE d.plan_id = p.id AND d.status = 'submitted')::int AS done,
       (SELECT count(*) FROM drills d WHERE d.plan_id = p.id AND d.status IN ('planned', 'draft'))::int AS open_runs
FROM drill_plans p
JOIN drill_scenarios sc ON sc.id = p.scenario_id
LEFT JOIN sites s ON s.id = p.site_id
LEFT JOIN systems sy ON sy.id = p.system_id
LEFT JOIN contractors ct ON ct.id = p.contractor_id
WHERE (sqlc.narg(site_id)::bigint IS NULL OR p.site_id = sqlc.narg(site_id))
  AND (sqlc.narg(system_id)::bigint IS NULL OR p.system_id = sqlc.narg(system_id))
  AND (sqlc.narg(scenario_id)::bigint IS NULL OR p.scenario_id = sqlc.narg(scenario_id))
  AND (sqlc.narg(contractor_id)::bigint IS NULL OR p.contractor_id = sqlc.narg(contractor_id))
  AND (sqlc.arg(q)::text = '' OR sc.name ILIKE '%' || sqlc.arg(q) || '%' OR p.location ILIKE '%' || sqlc.arg(q) || '%'
       OR p.plan_no::text = sqlc.arg(q))
  AND (NOT sqlc.arg(active_only)::boolean OR p.active)
ORDER BY p.plan_no;

-- name: GetDrillPlan :one
SELECT p.*, sc.name AS scenario_name,
       (SELECT count(*) FROM drills d WHERE d.plan_id = p.id AND d.status = 'submitted')::int AS done
FROM drill_plans p
JOIN drill_scenarios sc ON sc.id = p.scenario_id
WHERE p.id = $1;

-- name: CreateDrillPlan :one
INSERT INTO drill_plans (plan_no, drill_type, owner_sector, owner_department, system_id, site_id, location, scenario_id,
                         contractor_id, contractor_other, consultant, target_runs)
VALUES (sqlc.arg(plan_no), sqlc.arg(drill_type), sqlc.arg(owner_sector), sqlc.arg(owner_department), sqlc.narg(system_id),
        sqlc.narg(site_id), sqlc.arg(location), sqlc.arg(scenario_id), sqlc.narg(contractor_id), sqlc.arg(contractor_other),
        sqlc.arg(consultant), sqlc.arg(target_runs))
RETURNING id;

-- name: UpdateDrillPlan :exec
UPDATE drill_plans SET plan_no = sqlc.arg(plan_no), drill_type = sqlc.arg(drill_type), owner_sector = sqlc.arg(owner_sector),
    owner_department = sqlc.arg(owner_department), system_id = sqlc.narg(system_id), site_id = sqlc.narg(site_id),
    location = sqlc.arg(location), scenario_id = sqlc.arg(scenario_id), contractor_id = sqlc.narg(contractor_id),
    contractor_other = sqlc.arg(contractor_other), consultant = sqlc.arg(consultant), target_runs = sqlc.arg(target_runs),
    active = sqlc.arg(active), updated_at = now()
WHERE id = sqlc.arg(id);

-- The import: a row creates the plan or updates the one with its number.
-- name: UpsertDrillPlan :one
INSERT INTO drill_plans (plan_no, drill_type, owner_sector, owner_department, system_id, site_id, location, scenario_id,
                         contractor_id, contractor_other, consultant, target_runs)
VALUES (sqlc.arg(plan_no), sqlc.arg(drill_type), sqlc.arg(owner_sector), sqlc.arg(owner_department), sqlc.narg(system_id),
        sqlc.narg(site_id), sqlc.arg(location), sqlc.arg(scenario_id), sqlc.narg(contractor_id), sqlc.arg(contractor_other),
        sqlc.arg(consultant), sqlc.arg(target_runs))
ON CONFLICT (plan_no) DO UPDATE SET drill_type = EXCLUDED.drill_type, owner_sector = EXCLUDED.owner_sector,
    owner_department = EXCLUDED.owner_department, system_id = EXCLUDED.system_id, site_id = EXCLUDED.site_id,
    location = EXCLUDED.location, scenario_id = EXCLUDED.scenario_id, contractor_id = EXCLUDED.contractor_id,
    contractor_other = EXCLUDED.contractor_other, consultant = EXCLUDED.consultant, target_runs = EXCLUDED.target_runs,
    active = true, updated_at = now()
RETURNING (xmax = 0)::boolean AS inserted;

-- name: DeleteDrillPlan :execrows
DELETE FROM drill_plans p WHERE p.id = $1 AND NOT EXISTS (SELECT 1 FROM drills d WHERE d.plan_id = p.id);

-- Done against target per scenario, over its active plans.
-- name: ScenarioPlanProgress :many
SELECT p.scenario_id, sum(p.target_runs)::int AS target,
       (SELECT count(*) FROM drills d JOIN drill_plans p2 ON p2.id = d.plan_id
        WHERE p2.scenario_id = p.scenario_id AND p2.active AND d.status = 'submitted')::int AS done
FROM drill_plans p
WHERE p.active
GROUP BY p.scenario_id;

-- Scenario lookups for the import.
-- name: GetDrillScenarioByName :one
SELECT * FROM drill_scenarios WHERE lower(name) = lower(sqlc.arg(name)::text);

-- Fill a scenario's empty texts from the sheet; never overwrite.
-- name: FillDrillScenarioTexts :exec
UPDATE drill_scenarios SET
    target_system = CASE WHEN target_system = '' THEN sqlc.arg(target_system) ELSE target_system END,
    description = CASE WHEN description = '' THEN sqlc.arg(description) ELSE description END,
    method = CASE WHEN method = '' THEN sqlc.arg(method) ELSE method END,
    measure_method = CASE WHEN measure_method = '' THEN sqlc.arg(measure_method) ELSE measure_method END,
    mitigation = CASE WHEN mitigation = '' THEN sqlc.arg(mitigation) ELSE mitigation END,
    system_id = COALESCE(system_id, sqlc.narg(system_id)),
    updated_at = now()
WHERE id = sqlc.arg(id);

-- name: FillDrillCriterionGuidance :exec
UPDATE drill_criteria SET guidance = sqlc.arg(guidance), updated_at = now()
WHERE id = sqlc.arg(id) AND guidance = '';

-- name: FillDrillCriterionExpected :exec
UPDATE drill_criteria SET expected = sqlc.arg(expected), updated_at = now()
WHERE id = sqlc.arg(id) AND expected = '';

-- name: SetDrillCriterionWeight :exec
UPDATE drill_criteria SET weight = sqlc.arg(weight), updated_at = now() WHERE id = sqlc.arg(id);
