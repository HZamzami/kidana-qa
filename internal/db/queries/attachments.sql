-- name: CreateAttachment :one
INSERT INTO attachments (inspection_id, criterion_id, finding_id, storage_key, filename, content_type, size_bytes, uploaded_by,
                         purpose, kind, signer_name, signer_role, lat, lng, accuracy, captured_at, annotated_of, incident_id, drill_id, drill_pos, external_report_id, violation_record_id, phase)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, sqlc.arg(purpose), sqlc.arg(kind), sqlc.arg(signer_name), sqlc.arg(signer_role),
        sqlc.narg(lat), sqlc.narg(lng), sqlc.narg(accuracy), sqlc.narg(captured_at), sqlc.narg(annotated_of), sqlc.narg(incident_id), sqlc.narg(drill_id), sqlc.narg(drill_pos), sqlc.narg(external_report_id), sqlc.narg(violation_record_id), sqlc.arg(phase))
RETURNING *;

-- name: GetAttachment :one
SELECT * FROM attachments WHERE id = $1;

-- name: ListAttachmentsByInspection :many
SELECT * FROM attachments WHERE inspection_id = $1 ORDER BY created_at;

-- name: ListAttachmentsByFinding :many
SELECT * FROM attachments WHERE finding_id = $1 ORDER BY created_at;

-- name: DeleteAttachment :exec
DELETE FROM attachments WHERE id = $1;

-- name: ListAttachmentsByWorkOrder :many
SELECT a.* FROM attachments a
LEFT JOIN inspections i ON i.id = a.inspection_id
LEFT JOIN findings f ON f.id = a.finding_id
LEFT JOIN incidents n ON n.id = a.incident_id
WHERE i.work_order_id = $1 OR f.work_order_id = $1 OR n.work_order_id = $1;

-- Photos and signatures of several inspections, for printing.
-- name: ListAttachmentsForInspections :many
SELECT * FROM attachments WHERE inspection_id = ANY(sqlc.arg(ids)::bigint[]) ORDER BY inspection_id, created_at;

-- Evidence photos of several findings, for printing.
-- name: ListAttachmentsForFindings :many
SELECT * FROM attachments WHERE finding_id = ANY(sqlc.arg(ids)::bigint[]) ORDER BY finding_id, created_at;

-- name: ListAttachmentsByDrill :many
SELECT * FROM attachments WHERE drill_id = $1 ORDER BY drill_pos NULLS FIRST, created_at;
