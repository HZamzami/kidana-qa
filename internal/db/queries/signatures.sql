-- name: CreateSignature :one
INSERT INTO signatures (work_order_id, inspection_id, purpose, signer_user_id, signer_name, method, image_key, image_sha256,
                        consent_version, consent_text, signed_at, ip, user_agent, lat, lng, accuracy, payload, content_hash, seal, verify_code,
                        reservations, violation_record_id)
VALUES (sqlc.arg(work_order_id), sqlc.narg(inspection_id), sqlc.arg(purpose), sqlc.narg(signer_user_id), sqlc.arg(signer_name),
        sqlc.arg(method), sqlc.arg(image_key), sqlc.arg(image_sha256), sqlc.arg(consent_version), sqlc.arg(consent_text),
        sqlc.arg(signed_at), sqlc.arg(ip), sqlc.arg(user_agent), sqlc.narg(lat), sqlc.narg(lng), sqlc.narg(accuracy),
        sqlc.arg(payload), sqlc.arg(content_hash), sqlc.arg(seal), sqlc.narg(verify_code), sqlc.arg(reservations), sqlc.narg(violation_record_id))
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
SELECT * FROM signatures WHERE work_order_id = $1 AND violation_record_id IS NULL ORDER BY signed_at DESC;

-- name: ListActiveSignaturesForWorkOrders :many
SELECT * FROM signatures WHERE work_order_id = ANY(sqlc.arg(ids)::bigint[]) AND revoked_at IS NULL AND violation_record_id IS NULL ORDER BY signed_at;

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

-- ---------------------------------------------------------------- contractor representative

-- name: SetRepAbsentReason :exec
UPDATE inspections SET rep_absent_reason = $2 WHERE id = $1;

-- ---------------------------------------------------------------- saved signatures

-- name: SetUserSignature :exec
UPDATE users SET signature_key = sqlc.narg(signature_key), signature_updated_at = CASE WHEN sqlc.narg(signature_key)::text IS NULL THEN NULL ELSE now() END
WHERE id = sqlc.arg(id);

-- name: ListSignaturesByRecord :many
SELECT * FROM signatures WHERE violation_record_id = $1 AND revoked_at IS NULL ORDER BY signed_at;
