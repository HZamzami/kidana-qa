-- الفرضيات: contractor response drills. See migration 00024.

-- ---------------------------------------------------------------- scenario library

-- name: ListDrillScenarios :many
SELECT sc.*, COALESCE(sy.name, '')::text AS system_name, COALESCE(sy.name_en, '')::text AS system_name_en,
       (SELECT count(*) FROM drill_criteria c WHERE c.scenario_id = sc.id AND c.active)::int AS criteria,
       (SELECT count(*) FROM drills d WHERE d.scenario_id = sc.id AND d.status = 'submitted')::int AS runs
FROM drill_scenarios sc
LEFT JOIN systems sy ON sy.id = sc.system_id
ORDER BY sc.active DESC, sc.target_system, sc.name;

-- name: GetDrillScenario :one
SELECT * FROM drill_scenarios WHERE id = $1;

-- Active criteria first, in order; retired ones after.
-- name: ListDrillCriteria :many
SELECT * FROM drill_criteria WHERE scenario_id = $1 ORDER BY active DESC, pos;

-- name: CreateDrillScenario :one
INSERT INTO drill_scenarios (name, target_system, system_id, description, method, mitigation, target_response_min,
                             pass_mark, measure_method)
VALUES (sqlc.arg(name), sqlc.arg(target_system), sqlc.narg(system_id), sqlc.arg(description), sqlc.arg(method),
        sqlc.arg(mitigation), sqlc.narg(target_response_min), sqlc.arg(pass_mark), sqlc.arg(measure_method))
RETURNING id;

-- name: UpdateDrillScenario :exec
UPDATE drill_scenarios SET name = sqlc.arg(name), target_system = sqlc.arg(target_system), system_id = sqlc.narg(system_id),
    description = sqlc.arg(description), method = sqlc.arg(method), mitigation = sqlc.arg(mitigation),
    target_response_min = sqlc.narg(target_response_min), active = sqlc.arg(active),
    pass_mark = sqlc.arg(pass_mark), measure_method = sqlc.arg(measure_method), updated_at = now()
WHERE id = sqlc.arg(id);

-- name: AddDrillCriterion :one
INSERT INTO drill_criteria (scenario_id, pos, label, expected, guidance, weight)
VALUES (sqlc.arg(scenario_id), sqlc.arg(pos), sqlc.arg(label), sqlc.arg(expected), sqlc.arg(guidance), sqlc.arg(weight))
RETURNING id;

-- name: UpdateDrillCriterion :execrows
UPDATE drill_criteria SET pos = sqlc.arg(pos), label = sqlc.arg(label), expected = sqlc.arg(expected),
    guidance = sqlc.arg(guidance), weight = sqlc.arg(weight), active = true, updated_at = now()
WHERE id = sqlc.arg(id) AND scenario_id = sqlc.arg(scenario_id);

-- A criterion used by a run is retired, never deleted, so old runs keep it.
-- name: RemoveDrillCriterion :exec
UPDATE drill_criteria c SET active = false, weight = 0, pos = sqlc.arg(retired_pos), updated_at = now()
WHERE c.id = sqlc.arg(id) AND EXISTS (SELECT 1 FROM drill_results r WHERE r.criterion_id = c.id);

-- name: DeleteUnusedDrillCriterion :exec
DELETE FROM drill_criteria c
WHERE c.id = $1 AND NOT EXISTS (SELECT 1 FROM drill_results r WHERE r.criterion_id = c.id);

-- Submitted runs of a scenario, to recalculate after its weights change.
-- name: ListSubmittedDrillIDs :many
SELECT id FROM drills WHERE scenario_id = $1 AND status = 'submitted' ORDER BY id;

-- name: SetDrillScore :exec
UPDATE drills SET score = sqlc.narg(score), passed = sqlc.narg(passed) WHERE id = sqlc.arg(id);

-- ---------------------------------------------------------------- runs

-- The ref counts فرضيات within the year: FRD-2026-0001. repeat_no is the
-- nth run of this scenario at this site.
-- name: CreateDrill :one
INSERT INTO drills (ref, scenario_id, site_id, location, system_id, contractor_id, consultant, status, repeat_no,
                    evaluator_id, planned_by, planned_on, created_by, contractor_other, plan_id)
VALUES (
    (SELECT 'FRD-' || to_char(now() AT TIME ZONE 'Asia/Riyadh', 'YYYY') || '-' ||
            lpad((count(*) + 1)::text, 4, '0')
     FROM drills WHERE ref LIKE 'FRD-' || to_char(now() AT TIME ZONE 'Asia/Riyadh', 'YYYY') || '-%'),
    sqlc.arg(scenario_id), sqlc.arg(site_id), sqlc.arg(location), sqlc.narg(system_id), sqlc.narg(contractor_id),
    sqlc.arg(consultant), sqlc.arg(status),
    (SELECT count(*) + 1 FROM drills WHERE scenario_id = sqlc.arg(scenario_id) AND site_id = sqlc.arg(site_id)),
    sqlc.narg(evaluator_id), sqlc.narg(planned_by), sqlc.narg(planned_on), sqlc.narg(created_by), sqlc.arg(contractor_other),
    sqlc.narg(plan_id)
)
RETURNING id;

-- Copies the scenario's criteria into the run, so editing the library later
-- never changes a past فرضية.
-- name: CopyDrillCriteria :exec
INSERT INTO drill_results (drill_id, pos, label, expected, criterion_id)
SELECT sqlc.arg(drill_id), c.pos, c.label, c.expected, c.id FROM drill_criteria c
WHERE c.scenario_id = sqlc.arg(scenario_id) AND c.active;

-- name: GetDrill :one
SELECT d.*, sc.name AS scenario_name, sc.target_system, sc.description AS scenario_description, sc.method, sc.mitigation,
       sc.target_response_min, sc.pass_mark, sc.measure_method, sc.needs_power, sc.needs_water, sc.water_point,
       s.name AS site_name, s.name_en AS site_name_en,
       COALESCE(sy.name, '')::text AS system_name, COALESCE(sy.name_en, '')::text AS system_name_en,
       COALESCE(ct.name, NULLIF(d.contractor_other, ''), '')::text AS contractor_name,
       COALESCE(ct.name_en, NULLIF(d.contractor_other, ''), '')::text AS contractor_name_en,
       COALESCE(ev.name, '')::text AS evaluator_name, COALESCE(pb.name, '')::text AS planned_by_name
FROM drills d
JOIN drill_scenarios sc ON sc.id = d.scenario_id
JOIN sites s ON s.id = d.site_id
LEFT JOIN systems sy ON sy.id = COALESCE(d.system_id, sc.system_id)
LEFT JOIN contractors ct ON ct.id = d.contractor_id
LEFT JOIN users ev ON ev.id = d.evaluator_id
LEFT JOIN users pb ON pb.id = d.planned_by
WHERE d.id = $1;

-- A run's results with the library criterion's current text, guidance and
-- weight (weight -1 when the criterion is gone; the copied text then shows).
-- name: ListDrillResults :many
SELECT r.id, r.drill_id, r.pos, COALESCE(c.label, r.label)::text AS label, COALESCE(c.expected, r.expected)::text AS expected,
       r.result, r.reason, r.note, r.criterion_id,
       COALESCE(c.guidance, '')::text AS guidance, COALESCE(c.weight, -1)::double precision AS weight,
       COALESCE(NOT c.active, false)::boolean AS retired
FROM drill_results r
LEFT JOIN drill_criteria c ON c.id = r.criterion_id
WHERE r.drill_id = $1
ORDER BY r.pos;

-- name: SetDrillResult :exec
UPDATE drill_results SET result = sqlc.narg(result), reason = sqlc.arg(reason), note = sqlc.arg(note)
WHERE drill_id = sqlc.arg(drill_id) AND pos = sqlc.arg(pos);

-- name: FailAllDrillResults :exec
UPDATE drill_results SET result = 'fail', reason = 'no_show' WHERE drill_id = $1;

-- name: StartDrill :exec
UPDATE drills SET status = 'draft', started_at = COALESCE(started_at, now()),
    evaluator_id = COALESCE(evaluator_id, sqlc.narg(evaluator_id)), updated_at = now()
WHERE id = sqlc.arg(id) AND status <> 'submitted';

-- name: UpdateDrillTimes :exec
UPDATE drills SET reported_at = sqlc.narg(reported_at), arrived_at = sqlc.narg(arrived_at),
    restored_at = sqlc.narg(restored_at), no_show = sqlc.arg(no_show), updated_at = now()
WHERE id = sqlc.arg(id);

-- name: UpdateDrillDetails :exec
UPDATE drills SET location = sqlc.arg(location), ticket_no = sqlc.arg(ticket_no), asset_code = sqlc.arg(asset_code),
    parties = sqlc.arg(parties)::text[], services = sqlc.arg(services), consultant = sqlc.arg(consultant),
    contractor_id = sqlc.narg(contractor_id), contractor_other = sqlc.arg(contractor_other), note = sqlc.arg(note), updated_at = now()
WHERE id = sqlc.arg(id);

-- name: SubmitDrill :exec
UPDATE drills SET status = 'submitted', score = sqlc.narg(score), passed = sqlc.narg(passed), submitted_at = now(),
    lat = sqlc.narg(lat), lng = sqlc.narg(lng), accuracy = sqlc.narg(accuracy), updated_at = now()
WHERE id = sqlc.arg(id);

-- name: SetAttachmentPhase :exec
UPDATE attachments SET phase = sqlc.arg(phase) WHERE id = sqlc.arg(id) AND drill_id IS NOT NULL;

-- name: ReopenDrill :exec
UPDATE drills SET status = 'draft', score = NULL, passed = NULL, submitted_at = NULL, updated_at = now()
WHERE id = $1;

-- name: DeleteDrill :exec
DELETE FROM drills WHERE id = $1;

-- The day a فرضية belongs to: when it was submitted, else planned, else created.
-- name: ListDrills :many
SELECT d.id, d.ref, d.status, d.repeat_no, d.location, d.planned_on, d.reported_at, d.arrived_at, d.restored_at,
       d.no_show, d.score, d.passed, d.submitted_at, d.created_at, d.evaluator_id, d.contractor_id, d.site_id,
       d.scenario_id, d.ticket_no, d.asset_code, d.parties, d.services, d.consultant, d.note, d.contractor_other,
       sc.name AS scenario_name, sc.target_system,
       s.name AS site_name, s.name_en AS site_name_en,
       COALESCE(sy.name, '')::text AS system_name, COALESCE(sy.name_en, '')::text AS system_name_en,
       COALESCE(ct.name, NULLIF(d.contractor_other, ''), '')::text AS contractor_name,
       COALESCE(ct.name_en, NULLIF(d.contractor_other, ''), '')::text AS contractor_name_en,
       COALESCE(ev.name, '')::text AS evaluator_name,
       (COALESCE(d.submitted_at, d.planned_on::timestamptz, d.created_at) AT TIME ZONE 'Asia/Riyadh')::date AS day
FROM drills d
JOIN drill_scenarios sc ON sc.id = d.scenario_id
JOIN sites s ON s.id = d.site_id
LEFT JOIN systems sy ON sy.id = COALESCE(d.system_id, sc.system_id)
LEFT JOIN contractors ct ON ct.id = d.contractor_id
LEFT JOIN users ev ON ev.id = d.evaluator_id
WHERE (sqlc.narg(status)::drill_status IS NULL OR d.status = sqlc.narg(status))
  AND (sqlc.narg(site_id)::bigint IS NULL OR d.site_id = sqlc.narg(site_id))
  AND (sqlc.narg(contractor_id)::bigint IS NULL OR d.contractor_id = sqlc.narg(contractor_id))
  AND (sqlc.narg(scenario_id)::bigint IS NULL OR d.scenario_id = sqlc.narg(scenario_id))
  AND (sqlc.narg(system_id)::bigint IS NULL OR COALESCE(d.system_id, sc.system_id) = sqlc.narg(system_id))
  AND (sqlc.narg(evaluator_id)::bigint IS NULL OR d.evaluator_id = sqlc.narg(evaluator_id) OR d.created_by = sqlc.narg(evaluator_id))
  AND (sqlc.narg(from_date)::date IS NULL
       OR (COALESCE(d.submitted_at, d.planned_on::timestamptz, d.created_at) AT TIME ZONE 'Asia/Riyadh')::date >= sqlc.narg(from_date)::date)
  AND (sqlc.narg(to_date)::date IS NULL
       OR (COALESCE(d.submitted_at, d.planned_on::timestamptz, d.created_at) AT TIME ZONE 'Asia/Riyadh')::date <= sqlc.narg(to_date)::date)
ORDER BY CASE d.status WHEN 'draft' THEN 0 WHEN 'planned' THEN 1 ELSE 2 END,
         COALESCE(d.submitted_at, d.planned_on::timestamptz, d.created_at) DESC, d.id DESC
LIMIT 1000;

-- Results of the given فرضيات (dashboard and Excel).
-- name: ListDrillResultsFor :many
SELECT r.drill_id, r.pos, COALESCE(c.label, r.label)::text AS label, COALESCE(c.expected, r.expected)::text AS expected,
       r.result, r.reason, r.note, COALESCE(c.weight, -1)::double precision AS weight,
       COALESCE(NOT c.active, false)::boolean AS retired
FROM drill_results r
LEFT JOIN drill_criteria c ON c.id = r.criterion_id
WHERE r.drill_id = ANY(sqlc.arg(ids)::bigint[]) ORDER BY r.drill_id, r.pos;

-- Per contractor: submitted فرضيات in the period (the scorecard's fifth part).
-- name: ContractorDrillStats :many
SELECT d.contractor_id::bigint AS contractor_id,
       count(*) FILTER (WHERE d.score IS NOT NULL)::int AS runs,
       COALESCE(avg(d.score), -1)::double precision AS avg_score,
       count(*) FILTER (WHERE d.passed)::int AS passed,
       count(*) FILTER (WHERE d.no_show)::int AS no_shows,
       COALESCE(avg(extract(epoch FROM d.arrived_at - d.reported_at) / 60) FILTER (WHERE NOT d.no_show), -1)::double precision AS avg_response_min
FROM drills d
WHERE d.status = 'submitted' AND d.contractor_id IS NOT NULL
  AND (d.submitted_at AT TIME ZONE 'Asia/Riyadh')::date >= sqlc.arg(date_from)::date
  AND (d.submitted_at AT TIME ZONE 'Asia/Riyadh')::date <= sqlc.arg(date_to)::date
GROUP BY d.contractor_id;

-- name: ListDrillEvaluators :many
SELECT id, name FROM users WHERE active AND role IN ('admin', 'inspector', 'drill_evaluator') ORDER BY name;

-- name: ResetNoShowResults :exec
UPDATE drill_results SET result = NULL, reason = '' WHERE drill_id = $1 AND reason = 'no_show';

-- «الخدمات المتوفرة» from the availability settings, unless already answered.
-- name: SetDrillServicesIfEmpty :exec
UPDATE drills SET services = sqlc.arg(services) WHERE id = sqlc.arg(id) AND services = '';
