-- name: CreateSignature :one
INSERT INTO signatures (work_order_id, inspection_id, purpose, signer_user_id, signer_name, method, image_key, image_sha256,
                        consent_version, consent_text, signed_at, ip, user_agent, lat, lng, accuracy, payload, content_hash, seal, verify_code)
VALUES (sqlc.arg(work_order_id), sqlc.narg(inspection_id), sqlc.arg(purpose), sqlc.narg(signer_user_id), sqlc.arg(signer_name),
        sqlc.arg(method), sqlc.arg(image_key), sqlc.arg(image_sha256), sqlc.arg(consent_version), sqlc.arg(consent_text),
        sqlc.arg(signed_at), sqlc.arg(ip), sqlc.arg(user_agent), sqlc.narg(lat), sqlc.narg(lng), sqlc.narg(accuracy),
        sqlc.arg(payload), sqlc.arg(content_hash), sqlc.arg(seal), sqlc.narg(verify_code))
RETURNING *;

-- name: GetSignature :one
SELECT * FROM signatures WHERE id = $1;

-- name: GetSignatureByCode :one
SELECT * FROM signatures WHERE verify_code = $1;

-- Active and revoked signatures of one inspection, newest first.
-- name: ListSignaturesByInspection :many
SELECT * FROM signatures WHERE inspection_id = $1 ORDER BY revoked_at IS NOT NULL, signed_at DESC;

-- Every signature of one work order (also those of deleted drafts), newest first.
-- name: ListSignaturesByWorkOrder :many
SELECT * FROM signatures WHERE work_order_id = $1 ORDER BY signed_at DESC;

-- name: ListActiveSignaturesForWorkOrders :many
SELECT * FROM signatures WHERE work_order_id = ANY(sqlc.arg(ids)::bigint[]) AND revoked_at IS NULL ORDER BY signed_at;

-- name: GetActiveQualityApproval :one
SELECT * FROM signatures WHERE work_order_id = $1 AND purpose = 'quality_approval' AND revoked_at IS NULL;

-- name: GetActiveInspectionSignature :one
SELECT * FROM signatures WHERE inspection_id = $1 AND purpose = $2 AND revoked_at IS NULL;

-- name: RevokeInspectionSignatures :many
UPDATE signatures SET revoked_at = now(), revoked_by = sqlc.narg(revoked_by), revoked_reason = sqlc.arg(reason)
WHERE inspection_id = sqlc.arg(inspection_id) AND revoked_at IS NULL
RETURNING id;

-- name: RevokeQualityApproval :many
UPDATE signatures SET revoked_at = now(), revoked_by = sqlc.narg(revoked_by), revoked_reason = sqlc.arg(reason)
WHERE work_order_id = sqlc.arg(work_order_id) AND purpose = 'quality_approval' AND revoked_at IS NULL
RETURNING id;

-- name: ListSignatureKeysByWorkOrder :many
SELECT image_key FROM signatures WHERE work_order_id = $1;

-- ---------------------------------------------------------------- remote signing

-- name: CreateSignatureRequest :one
INSERT INTO signature_requests (inspection_id, contractor_id, requested_by) VALUES ($1, $2, $3) RETURNING *;

-- name: GetPendingSignatureRequest :one
SELECT * FROM signature_requests WHERE inspection_id = $1 AND status = 'pending';

-- The latest request of an inspection, whatever its state.
-- name: GetLatestSignatureRequest :one
SELECT r.*, COALESCE(u.name, '')::text AS closed_by_name
FROM signature_requests r LEFT JOIN users u ON u.id = r.closed_by
WHERE r.inspection_id = $1 ORDER BY r.created_at DESC, r.id DESC LIMIT 1;

-- name: ListLatestSignatureRequestsForInspections :many
SELECT DISTINCT ON (inspection_id) * FROM signature_requests
WHERE inspection_id = ANY(sqlc.arg(ids)::bigint[])
ORDER BY inspection_id, created_at DESC, id DESC;

-- Inspections waiting for the contractor's signature (contractor portal).
-- name: ListPendingSignatureRequestsForContractor :many
SELECT r.id, r.inspection_id, r.created_at, i.stage, i.attempt, i.inspected_on, i.score, i.passed,
       w.id AS work_order_id, w.ref AS wo_ref, w.description, u.name AS inspector_name
FROM signature_requests r
JOIN inspections i ON i.id = r.inspection_id
JOIN work_orders w ON w.id = i.work_order_id
JOIN users u ON u.id = i.inspector_id
WHERE r.contractor_id = $1 AND r.status = 'pending' AND i.status = 'submitted'
ORDER BY r.created_at;

-- name: CloseSignatureRequest :execrows
UPDATE signature_requests SET status = sqlc.arg(status), signature_id = sqlc.narg(signature_id),
       decline_reason = sqlc.arg(decline_reason), closed_at = now(), closed_by = sqlc.narg(closed_by)
WHERE id = sqlc.arg(id) AND status = 'pending';

-- name: CancelSignatureRequests :exec
UPDATE signature_requests SET status = 'cancelled', closed_at = now(), closed_by = sqlc.narg(closed_by)
WHERE inspection_id = sqlc.arg(inspection_id) AND status = 'pending';

-- name: SetRepAbsentReason :exec
UPDATE inspections SET rep_absent_reason = $2 WHERE id = $1;

-- ---------------------------------------------------------------- saved signatures

-- name: SetUserSignature :exec
UPDATE users SET signature_key = sqlc.narg(signature_key), signature_updated_at = CASE WHEN sqlc.narg(signature_key)::text IS NULL THEN NULL ELSE now() END
WHERE id = sqlc.arg(id);
