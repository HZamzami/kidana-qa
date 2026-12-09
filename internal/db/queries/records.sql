-- محضر إثبات حالة (violation records). See migration 00030.

-- The ref counts records within the year: MHD-2026-0001.
-- name: CreateRecord :one
INSERT INTO violation_records (ref, work_order_id, finding_id, site_id, location, contractor_id, occurred_at,
                               violation_type, violation_type_other, description, action_required, created_by)
VALUES (
    (SELECT 'MHD-' || to_char(now() AT TIME ZONE 'Asia/Riyadh', 'YYYY') || '-' ||
            lpad((count(*) + 1)::text, 4, '0')
     FROM violation_records WHERE ref LIKE 'MHD-' || to_char(now() AT TIME ZONE 'Asia/Riyadh', 'YYYY') || '-%'),
    sqlc.arg(work_order_id), sqlc.narg(finding_id), sqlc.arg(site_id), sqlc.arg(location), sqlc.narg(contractor_id),
    sqlc.arg(occurred_at), sqlc.arg(violation_type), sqlc.arg(violation_type_other), sqlc.arg(description),
    sqlc.arg(action_required), sqlc.narg(created_by)
)
RETURNING *;

-- name: UpdateRecord :exec
UPDATE violation_records SET location = sqlc.arg(location), occurred_at = sqlc.arg(occurred_at),
    violation_type = sqlc.arg(violation_type), violation_type_other = sqlc.arg(violation_type_other),
    description = sqlc.arg(description), action_required = sqlc.arg(action_required), updated_at = now()
WHERE id = sqlc.arg(id) AND status = 'draft';

-- name: GetRecord :one
SELECT r.*, w.ref AS wo_ref, s.name AS site_name, s.name_en AS site_name_en,
       COALESCE(c.name, '')::text AS contractor_name, COALESCE(c.name_en, '')::text AS contractor_name_en,
       COALESCE(u.name, '')::text AS created_by_name
FROM violation_records r
JOIN work_orders w ON w.id = r.work_order_id
JOIN sites s ON s.id = r.site_id
LEFT JOIN contractors c ON c.id = r.contractor_id
LEFT JOIN users u ON u.id = r.created_by
WHERE r.id = $1;

-- name: SignRecord :exec
UPDATE violation_records SET status = 'signed', signed_at = now(), rep_refused_reason = sqlc.arg(rep_refused_reason), updated_at = now()
WHERE id = sqlc.arg(id) AND status = 'draft';

-- name: DeleteRecord :exec
DELETE FROM violation_records WHERE id = $1 AND status = 'draft';

-- name: ListRecords :many
SELECT r.*, w.ref AS wo_ref, s.name AS site_name, s.name_en AS site_name_en,
       COALESCE(c.name, '')::text AS contractor_name, COALESCE(c.name_en, '')::text AS contractor_name_en
FROM violation_records r
JOIN work_orders w ON w.id = r.work_order_id
JOIN sites s ON s.id = r.site_id
LEFT JOIN contractors c ON c.id = r.contractor_id
WHERE (sqlc.narg(status)::text IS NULL OR r.status = sqlc.narg(status))
  AND (sqlc.narg(site_id)::bigint IS NULL OR r.site_id = sqlc.narg(site_id))
  AND (sqlc.narg(contractor_id)::bigint IS NULL OR r.contractor_id = sqlc.narg(contractor_id))
  AND (sqlc.narg(q)::text IS NULL
       OR r.ref ILIKE '%' || sqlc.narg(q) || '%'
       OR w.ref ILIKE '%' || sqlc.narg(q) || '%'
       OR r.description ILIKE '%' || sqlc.narg(q) || '%')
ORDER BY r.occurred_at DESC
LIMIT 500;

-- name: ListRecordsByWorkOrder :many
SELECT * FROM violation_records WHERE work_order_id = $1 ORDER BY occurred_at DESC;

-- name: ListRecordsByFinding :many
SELECT * FROM violation_records WHERE finding_id = $1 ORDER BY occurred_at DESC;

-- name: ListRecordWitnesses :many
SELECT * FROM violation_record_witnesses WHERE record_id = $1 ORDER BY pos;

-- name: DeleteRecordWitnesses :exec
DELETE FROM violation_record_witnesses WHERE record_id = $1;

-- name: AddRecordWitness :exec
INSERT INTO violation_record_witnesses (record_id, pos, name, phone) VALUES ($1, $2, $3, $4);

-- name: ListAttachmentsByRecord :many
SELECT * FROM attachments WHERE violation_record_id = $1 ORDER BY created_at;
