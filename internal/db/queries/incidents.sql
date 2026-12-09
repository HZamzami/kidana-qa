-- Safety incident reports (near miss / lost-time accident). See migration 00014.

-- The ref counts incidents within the year: INC-2026-0001.
-- name: CreateIncident :one
INSERT INTO incidents (ref, work_order_id, inspection_id, stage, site_id, system_id, contractor_id, contractor_name,
                       kind, occurred_at, location, event_type, event_type_other, description,
                       potential_severity, likelihood, risk, has_injury, person_name, person_phone, employer, employer_other,
                       job_title, injury_type, injury_type_other, body_part, treatment, days_lost, work_stopped,
                       immediate_action, factors, factors_other, reported_by)
VALUES (
    (SELECT 'INC-' || to_char(now() AT TIME ZONE 'Asia/Riyadh', 'YYYY') || '-' ||
            lpad((count(*) + 1)::text, 4, '0')
     FROM incidents WHERE ref LIKE 'INC-' || to_char(now() AT TIME ZONE 'Asia/Riyadh', 'YYYY') || '-%'),
    sqlc.narg(work_order_id), sqlc.narg(inspection_id), sqlc.narg(stage), sqlc.arg(site_id), sqlc.narg(system_id),
    sqlc.narg(contractor_id), sqlc.arg(contractor_name), sqlc.arg(kind), sqlc.arg(occurred_at),
    sqlc.arg(location), sqlc.arg(event_type), sqlc.arg(event_type_other), sqlc.arg(description),
    sqlc.arg(potential_severity), sqlc.arg(likelihood), sqlc.arg(risk), sqlc.arg(has_injury), sqlc.arg(person_name),
    sqlc.arg(person_phone), sqlc.arg(employer), sqlc.arg(employer_other),
    sqlc.arg(job_title), sqlc.arg(injury_type), sqlc.arg(injury_type_other), sqlc.arg(body_part), sqlc.arg(treatment),
    sqlc.narg(days_lost), sqlc.arg(work_stopped), sqlc.arg(immediate_action), sqlc.arg(factors)::text[],
    sqlc.arg(factors_other), sqlc.narg(reported_by)
)
RETURNING *;

-- name: GetIncident :one
SELECT n.*, COALESCE(w.ref, '')::text AS wo_ref,
       s.name AS site_name, s.name_en AS site_name_en,
       COALESCE(sy.name, '')::text AS system_name, COALESCE(sy.name_en, '')::text AS system_name_en,
       COALESCE(ct.name, n.contractor_name)::text AS contractor_label, COALESCE(ct.name_en, '')::text AS contractor_label_en,
       COALESCE(u.name, '')::text AS reported_by_name, COALESCE(cu.name, '')::text AS closed_by_name
FROM incidents n
LEFT JOIN work_orders w ON w.id = n.work_order_id
JOIN sites s ON s.id = n.site_id
LEFT JOIN systems sy ON sy.id = n.system_id
LEFT JOIN contractors ct ON ct.id = n.contractor_id
LEFT JOIN users u ON u.id = n.reported_by
LEFT JOIN users cu ON cu.id = n.closed_by
WHERE n.id = $1;

-- name: UpdateIncident :one
UPDATE incidents SET kind = sqlc.arg(kind), occurred_at = sqlc.arg(occurred_at), location = sqlc.arg(location),
    inspection_id = CASE WHEN work_order_id IS DISTINCT FROM sqlc.narg(work_order_id) THEN NULL ELSE inspection_id END,
    stage = CASE WHEN work_order_id IS DISTINCT FROM sqlc.narg(work_order_id) THEN NULL ELSE stage END,
    work_order_id = sqlc.narg(work_order_id), site_id = sqlc.arg(site_id), system_id = sqlc.narg(system_id),
    contractor_id = sqlc.narg(contractor_id), contractor_name = sqlc.arg(contractor_name),
    event_type = sqlc.arg(event_type), event_type_other = sqlc.arg(event_type_other), description = sqlc.arg(description),
    potential_severity = sqlc.arg(potential_severity), likelihood = sqlc.arg(likelihood), risk = sqlc.arg(risk),
    has_injury = sqlc.arg(has_injury), person_name = sqlc.arg(person_name), person_phone = sqlc.arg(person_phone),
    employer = sqlc.arg(employer), employer_other = sqlc.arg(employer_other), job_title = sqlc.arg(job_title),
    injury_type = sqlc.arg(injury_type), injury_type_other = sqlc.arg(injury_type_other), body_part = sqlc.arg(body_part),
    treatment = sqlc.arg(treatment), days_lost = sqlc.narg(days_lost), work_stopped = sqlc.arg(work_stopped),
    immediate_action = sqlc.arg(immediate_action), factors = sqlc.arg(factors)::text[], factors_other = sqlc.arg(factors_other),
    updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: CloseIncident :exec
UPDATE incidents SET status = 'closed', days_lost = sqlc.narg(days_lost), closure_note = sqlc.arg(closure_note),
    closed_at = now(), closed_by = sqlc.narg(closed_by), updated_at = now()
WHERE id = sqlc.arg(id);

-- name: ReopenIncident :exec
UPDATE incidents SET status = 'open', closed_at = NULL, closed_by = NULL, updated_at = now()
WHERE id = $1;

-- name: DeleteIncident :exec
DELETE FROM incidents WHERE id = $1;

-- name: ListIncidentsByWorkOrder :many
SELECT * FROM incidents WHERE work_order_id = $1 ORDER BY occurred_at DESC;

-- name: ListIncidentsByInspection :many
SELECT * FROM incidents WHERE inspection_id = $1 ORDER BY occurred_at;

-- name: ListIncidentsForWorkOrders :many
SELECT * FROM incidents WHERE work_order_id = ANY(sqlc.arg(ids)::bigint[]) ORDER BY work_order_id, occurred_at;

-- name: ListIncidents :many
SELECT n.*, COALESCE(w.ref, '')::text AS wo_ref, s.name AS site_name, s.name_en AS site_name_en,
       COALESCE(ct.name, n.contractor_name)::text AS contractor_label, COALESCE(ct.name_en, '')::text AS contractor_label_en
FROM incidents n
LEFT JOIN work_orders w ON w.id = n.work_order_id
JOIN sites s ON s.id = n.site_id
LEFT JOIN contractors ct ON ct.id = n.contractor_id
WHERE (sqlc.narg(kind)::incident_kind IS NULL OR n.kind = sqlc.narg(kind))
  AND (sqlc.narg(status)::incident_status IS NULL OR n.status = sqlc.narg(status))
  AND (NOT sqlc.arg(open_only)::boolean OR n.status <> 'closed')
  AND (sqlc.narg(site_id)::bigint IS NULL OR n.site_id = sqlc.narg(site_id))
  AND (sqlc.narg(contractor_id)::bigint IS NULL OR n.contractor_id = sqlc.narg(contractor_id))
  AND (sqlc.narg(from_date)::date IS NULL OR n.occurred_at >= sqlc.narg(from_date)::date)
  AND (sqlc.narg(to_date)::date IS NULL OR n.occurred_at < sqlc.narg(to_date)::date + 1)
  AND (sqlc.narg(q)::text IS NULL
       OR n.ref ILIKE '%' || sqlc.narg(q) || '%'
       OR w.ref ILIKE '%' || sqlc.narg(q) || '%'
       OR n.contractor_name ILIKE '%' || sqlc.narg(q) || '%'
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
LEFT JOIN work_orders w ON w.id = n.work_order_id
WHERE (sqlc.narg(site_id)::bigint IS NULL OR n.site_id = sqlc.narg(site_id))
  AND (sqlc.narg(system_id)::bigint IS NULL OR n.system_id = sqlc.narg(system_id))
  AND (sqlc.narg(asset_group_id)::bigint IS NULL OR w.asset_group_id = sqlc.narg(asset_group_id))
  AND (sqlc.narg(contractor_id)::bigint IS NULL OR n.contractor_id = sqlc.narg(contractor_id))
  AND (sqlc.narg(type)::wo_type IS NULL OR w.type = sqlc.narg(type));

-- name: ListFindingsByIncident :many
SELECT * FROM findings WHERE incident_id = $1 ORDER BY created_at;

-- name: SetFindingIncident :exec
UPDATE findings SET incident_id = $2 WHERE id = $1;

-- Photos of the report itself (external report files are listed with them).
-- name: ListAttachmentsByIncident :many
SELECT * FROM attachments WHERE incident_id = $1 AND external_report_id IS NULL ORDER BY created_at;

-- name: ListIncidentWitnesses :many
SELECT * FROM incident_witnesses WHERE incident_id = $1 ORDER BY pos;

-- name: ListIncidentWitnessesFor :many
SELECT * FROM incident_witnesses WHERE incident_id = ANY(sqlc.arg(ids)::bigint[]) ORDER BY incident_id, pos;

-- name: DeleteIncidentWitnesses :exec
DELETE FROM incident_witnesses WHERE incident_id = $1;

-- name: AddIncidentWitness :exec
INSERT INTO incident_witnesses (incident_id, pos, name, phone) VALUES ($1, $2, $3, $4);

-- name: ListExternalReports :many
SELECT r.*, COALESCE(a.id, 0)::bigint AS file_id, COALESCE(a.content_type, '')::text AS file_type, COALESCE(a.filename, '')::text AS file_name
FROM incident_external_reports r
LEFT JOIN LATERAL (
    SELECT id, content_type, filename FROM attachments WHERE external_report_id = r.id ORDER BY id LIMIT 1
) a ON true
WHERE r.incident_id = $1
ORDER BY r.created_at;

-- name: CreateExternalReport :one
INSERT INTO incident_external_reports (incident_id, issuer, issuer_other, report_no, report_date, note, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetExternalReport :one
SELECT * FROM incident_external_reports WHERE id = $1;

-- name: DeleteExternalReport :exec
DELETE FROM incident_external_reports WHERE id = $1;

-- name: ListExternalReportFiles :many
SELECT storage_key FROM attachments WHERE external_report_id = $1;

-- Every stored file of a report (photos and external report files).
-- name: ListIncidentFileKeys :many
SELECT storage_key FROM attachments WHERE incident_id = $1;
