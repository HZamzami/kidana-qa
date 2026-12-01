-- Safety incident reports (near miss / lost-time accident). See migration 00014.

-- The ref counts incidents within the year: INC-2026-0001.
-- name: CreateIncident :one
INSERT INTO incidents (ref, work_order_id, inspection_id, stage, kind, occurred_at, location, event_type, description,
                       potential_severity, likelihood, risk, person_name, employer, job_title, injury_type, body_part,
                       treatment, days_lost, return_date, work_stopped, immediate_action, factors, witnesses, reported_by)
VALUES (
    (SELECT 'INC-' || to_char(now() AT TIME ZONE 'Asia/Riyadh', 'YYYY') || '-' ||
            lpad((count(*) + 1)::text, 4, '0')
     FROM incidents WHERE ref LIKE 'INC-' || to_char(now() AT TIME ZONE 'Asia/Riyadh', 'YYYY') || '-%'),
    sqlc.arg(work_order_id), sqlc.narg(inspection_id), sqlc.narg(stage), sqlc.arg(kind), sqlc.arg(occurred_at),
    sqlc.arg(location), sqlc.arg(event_type), sqlc.arg(description),
    sqlc.arg(potential_severity), sqlc.arg(likelihood), sqlc.arg(risk), sqlc.arg(person_name), sqlc.arg(employer),
    sqlc.arg(job_title), sqlc.arg(injury_type), sqlc.arg(body_part), sqlc.arg(treatment), sqlc.narg(days_lost),
    sqlc.narg(return_date), sqlc.arg(work_stopped), sqlc.arg(immediate_action), sqlc.arg(factors)::text[],
    sqlc.arg(witnesses), sqlc.narg(reported_by)
)
RETURNING *;

-- name: GetIncident :one
SELECT n.*, w.ref AS wo_ref, w.contractor_id AS wo_contractor_id, w.site_id AS wo_site_id,
       s.name AS site_name, s.name_en AS site_name_en,
       COALESCE(ct.name, '')::text AS contractor_name, COALESCE(ct.name_en, '')::text AS contractor_name_en,
       COALESCE(u.name, '')::text AS reported_by_name, COALESCE(cu.name, '')::text AS closed_by_name
FROM incidents n
JOIN work_orders w ON w.id = n.work_order_id
JOIN sites s ON s.id = w.site_id
LEFT JOIN contractors ct ON ct.id = w.contractor_id
LEFT JOIN users u ON u.id = n.reported_by
LEFT JOIN users cu ON cu.id = n.closed_by
WHERE n.id = $1;

-- name: UpdateIncident :one
UPDATE incidents SET kind = sqlc.arg(kind), occurred_at = sqlc.arg(occurred_at), location = sqlc.arg(location),
    event_type = sqlc.arg(event_type), description = sqlc.arg(description),
    potential_severity = sqlc.arg(potential_severity), likelihood = sqlc.arg(likelihood), risk = sqlc.arg(risk),
    person_name = sqlc.arg(person_name), employer = sqlc.arg(employer), job_title = sqlc.arg(job_title),
    injury_type = sqlc.arg(injury_type), body_part = sqlc.arg(body_part), treatment = sqlc.arg(treatment),
    days_lost = sqlc.narg(days_lost), return_date = sqlc.narg(return_date), work_stopped = sqlc.arg(work_stopped),
    immediate_action = sqlc.arg(immediate_action), factors = sqlc.arg(factors)::text[], witnesses = sqlc.arg(witnesses),
    updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: SetIncidentInvestigation :exec
UPDATE incidents SET status = sqlc.arg(status), root_cause_category = sqlc.narg(root_cause_category),
    root_cause = sqlc.arg(root_cause), days_lost = sqlc.narg(days_lost), return_date = sqlc.narg(return_date),
    closure_note = sqlc.arg(closure_note),
    closed_at = CASE WHEN sqlc.arg(status)::incident_status = 'closed' THEN COALESCE(closed_at, now()) END,
    closed_by = CASE WHEN sqlc.arg(status)::incident_status = 'closed' THEN COALESCE(closed_by, sqlc.narg(closed_by)) END,
    updated_at = now()
WHERE id = sqlc.arg(id);

-- name: DeleteIncident :exec
DELETE FROM incidents WHERE id = $1;

-- name: ListIncidentsByWorkOrder :many
SELECT * FROM incidents WHERE work_order_id = $1 ORDER BY occurred_at DESC;

-- name: ListIncidentsByInspection :many
SELECT * FROM incidents WHERE inspection_id = $1 ORDER BY occurred_at;

-- name: ListIncidentsForWorkOrders :many
SELECT * FROM incidents WHERE work_order_id = ANY(sqlc.arg(ids)::bigint[]) ORDER BY work_order_id, occurred_at;

-- name: ListIncidents :many
SELECT n.*, w.ref AS wo_ref, s.name AS site_name, s.name_en AS site_name_en,
       COALESCE(ct.name, '')::text AS contractor_name, COALESCE(ct.name_en, '')::text AS contractor_name_en
FROM incidents n
JOIN work_orders w ON w.id = n.work_order_id
JOIN sites s ON s.id = w.site_id
LEFT JOIN contractors ct ON ct.id = w.contractor_id
WHERE (sqlc.narg(kind)::incident_kind IS NULL OR n.kind = sqlc.narg(kind))
  AND (sqlc.narg(status)::incident_status IS NULL OR n.status = sqlc.narg(status))
  AND (NOT sqlc.arg(open_only)::boolean OR n.status <> 'closed')
  AND (sqlc.narg(site_id)::bigint IS NULL OR w.site_id = sqlc.narg(site_id))
  AND (sqlc.narg(contractor_id)::bigint IS NULL OR w.contractor_id = sqlc.narg(contractor_id))
  AND (sqlc.narg(from_date)::date IS NULL OR n.occurred_at >= sqlc.narg(from_date)::date)
  AND (sqlc.narg(to_date)::date IS NULL OR n.occurred_at < sqlc.narg(to_date)::date + 1)
  AND (sqlc.narg(q)::text IS NULL
       OR n.ref ILIKE '%' || sqlc.narg(q) || '%'
       OR w.ref ILIKE '%' || sqlc.narg(q) || '%'
       OR n.description ILIKE '%' || sqlc.narg(q) || '%')
ORDER BY n.occurred_at DESC
LIMIT 500;

-- Safety counts in the report scope (same work-order filters as FindingStats)
-- plus the most recent lost-time accident ever in that scope.
-- name: IncidentStats :one
SELECT
    count(*) FILTER (WHERE n.kind = 'lta' AND (sqlc.narg(from_date)::date IS NULL OR n.occurred_at >= sqlc.narg(from_date)::date)
                     AND (sqlc.narg(to_date)::date IS NULL OR n.occurred_at < sqlc.narg(to_date)::date + 1))::int AS lta_count,
    count(*) FILTER (WHERE n.kind = 'near_miss' AND (sqlc.narg(from_date)::date IS NULL OR n.occurred_at >= sqlc.narg(from_date)::date)
                     AND (sqlc.narg(to_date)::date IS NULL OR n.occurred_at < sqlc.narg(to_date)::date + 1))::int AS near_miss_count,
    count(*) FILTER (WHERE n.kind = 'near_miss' AND n.risk = 'high' AND n.status <> 'closed')::int AS open_high_risk,
    COALESCE(sum(n.days_lost) FILTER (WHERE n.kind = 'lta' AND (sqlc.narg(from_date)::date IS NULL OR n.occurred_at >= sqlc.narg(from_date)::date)
                     AND (sqlc.narg(to_date)::date IS NULL OR n.occurred_at < sqlc.narg(to_date)::date + 1)), 0)::int AS days_lost,
    COALESCE(max(n.occurred_at) FILTER (WHERE n.kind = 'lta'), '0001-01-01T00:00:00Z')::timestamptz AS last_lta
FROM incidents n
JOIN work_orders w ON w.id = n.work_order_id
WHERE (sqlc.narg(site_id)::bigint IS NULL OR w.site_id = sqlc.narg(site_id))
  AND (sqlc.narg(system_id)::bigint IS NULL OR w.system_id = sqlc.narg(system_id))
  AND (sqlc.narg(asset_group_id)::bigint IS NULL OR w.asset_group_id = sqlc.narg(asset_group_id))
  AND (sqlc.narg(contractor_id)::bigint IS NULL OR w.contractor_id = sqlc.narg(contractor_id))
  AND (sqlc.narg(type)::wo_type IS NULL OR w.type = sqlc.narg(type));

-- name: ListFindingsByIncident :many
SELECT * FROM findings WHERE incident_id = $1 ORDER BY created_at;

-- name: SetFindingIncident :exec
UPDATE findings SET incident_id = $2 WHERE id = $1;

-- name: ListAttachmentsByIncident :many
SELECT * FROM attachments WHERE incident_id = $1 ORDER BY created_at;
