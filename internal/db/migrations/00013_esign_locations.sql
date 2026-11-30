-- +goose Up
-- Map pins on sites, assets and work orders, and electronic signatures with
-- an evidence record: who signed, when, from where, what they agreed to, and
-- a SHA-256 seal of the signed content so later changes can be detected.

ALTER TABLE sites
    ADD COLUMN lat double precision,
    ADD COLUMN lng double precision,
    ADD CONSTRAINT sites_pin_chk CHECK ((lat IS NULL) = (lng IS NULL) AND lat BETWEEN -90 AND 90 AND lng BETWEEN -180 AND 180);
ALTER TABLE assets
    ADD COLUMN lat double precision,
    ADD COLUMN lng double precision,
    ADD CONSTRAINT assets_pin_chk CHECK ((lat IS NULL) = (lng IS NULL) AND lat BETWEEN -90 AND 90 AND lng BETWEEN -180 AND 180);
ALTER TABLE work_orders
    ADD COLUMN lat double precision,
    ADD COLUMN lng double precision,
    ADD CONSTRAINT work_orders_pin_chk CHECK ((lat IS NULL) = (lng IS NULL) AND lat BETWEEN -90 AND 90 AND lng BETWEEN -180 AND 180);

-- A user's saved signature (an image in the file store), applied with one tap.
ALTER TABLE users
    ADD COLUMN signature_key        text,
    ADD COLUMN signature_updated_at timestamptz;

-- Why the contractor's representative did not sign on site.
ALTER TABLE inspections ADD COLUMN rep_absent_reason text NOT NULL DEFAULT '';

CREATE TABLE signatures (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    work_order_id   bigint      NOT NULL REFERENCES work_orders (id) ON DELETE CASCADE,
    -- Kept when a draft is deleted after a reopen: the record must outlive it.
    inspection_id   bigint      REFERENCES inspections (id) ON DELETE SET NULL,
    purpose         text        NOT NULL CHECK (purpose IN ('inspector', 'contractor_rep', 'quality_approval')),
    signer_user_id  bigint      REFERENCES users (id),
    signer_name     text        NOT NULL,
    method          text        NOT NULL CHECK (method IN ('drawn', 'typed', 'uploaded', 'saved', 'legacy')),
    image_key       text        NOT NULL,
    image_sha256    text        NOT NULL DEFAULT '',
    consent_version text        NOT NULL DEFAULT '',
    consent_text    text        NOT NULL DEFAULT '',
    signed_at       timestamptz NOT NULL DEFAULT now(),
    ip              text        NOT NULL DEFAULT '',
    user_agent      text        NOT NULL DEFAULT '',
    lat             double precision,
    lng             double precision,
    accuracy        real,
    payload         jsonb       NOT NULL DEFAULT '{}',
    content_hash    text        NOT NULL DEFAULT '',   -- SHA-256 of the canonical signed envelope
    seal            text        NOT NULL DEFAULT '',   -- HMAC-SHA256 of content_hash with the server's SIGNING_KEY
    verify_code     text        UNIQUE,                 -- NULL for signatures made before sealing existed
    revoked_at      timestamptz,
    revoked_by      bigint      REFERENCES users (id),
    revoked_reason  text        NOT NULL DEFAULT '',
    CHECK (purpose <> 'quality_approval' OR inspection_id IS NULL)
);
CREATE INDEX signatures_wo_idx ON signatures (work_order_id);
CREATE INDEX signatures_inspection_idx ON signatures (inspection_id);
CREATE UNIQUE INDEX signatures_active_inspection_uq ON signatures (inspection_id, purpose)
    WHERE revoked_at IS NULL AND inspection_id IS NOT NULL;
CREATE UNIQUE INDEX signatures_active_approval_uq ON signatures (work_order_id)
    WHERE revoked_at IS NULL AND purpose = 'quality_approval';

-- The contractor's representative signs later from the contractor portal.
CREATE TABLE signature_requests (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    inspection_id  bigint      NOT NULL REFERENCES inspections (id) ON DELETE CASCADE,
    contractor_id  bigint      NOT NULL REFERENCES contractors (id),
    requested_by   bigint      REFERENCES users (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    status         text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'signed', 'declined', 'cancelled')),
    signature_id   bigint      REFERENCES signatures (id),
    decline_reason text        NOT NULL DEFAULT '',
    closed_at      timestamptz,
    closed_by      bigint      REFERENCES users (id)
);
CREATE UNIQUE INDEX signature_requests_pending_uq ON signature_requests (inspection_id) WHERE status = 'pending';
CREATE INDEX signature_requests_contractor_idx ON signature_requests (contractor_id) WHERE status = 'pending';

-- Signatures drawn before this migration move over as unsealed ("legacy").
INSERT INTO signatures (work_order_id, inspection_id, purpose, signer_user_id, signer_name, method, image_key,
                        signed_at, lat, lng, accuracy)
SELECT i.work_order_id, a.inspection_id, a.signer_role, CASE WHEN a.signer_role = 'inspector' THEN a.uploaded_by END,
       a.signer_name, 'legacy', a.storage_key, a.created_at, a.lat, a.lng, a.accuracy
FROM attachments a
JOIN inspections i ON i.id = a.inspection_id
WHERE a.kind = 'signature' AND a.signer_role IN ('inspector', 'contractor_rep')
ORDER BY a.created_at;
-- Only the newest per inspection and role stays active, as the print showed.
UPDATE signatures s SET revoked_at = s.signed_at, revoked_reason = 'superseded'
WHERE s.method = 'legacy' AND EXISTS (
    SELECT 1 FROM signatures n WHERE n.method = 'legacy' AND n.inspection_id = s.inspection_id
      AND n.purpose = s.purpose AND n.id > s.id);
DELETE FROM attachments WHERE kind = 'signature';

-- +goose Down
INSERT INTO attachments (inspection_id, storage_key, filename, content_type, size_bytes, uploaded_by, created_at,
                         kind, signer_name, signer_role, lat, lng, accuracy)
SELECT inspection_id, image_key, purpose || '.png', 'image/png', 0, signer_user_id, signed_at,
       'signature', signer_name, purpose, lat, lng, accuracy
FROM signatures WHERE inspection_id IS NOT NULL AND purpose <> 'quality_approval' AND revoked_at IS NULL;
DROP TABLE signature_requests;
DROP TABLE signatures;
ALTER TABLE inspections DROP COLUMN rep_absent_reason;
ALTER TABLE users DROP COLUMN signature_updated_at, DROP COLUMN signature_key;
ALTER TABLE work_orders DROP CONSTRAINT work_orders_pin_chk, DROP COLUMN lng, DROP COLUMN lat;
ALTER TABLE assets DROP CONSTRAINT assets_pin_chk, DROP COLUMN lng, DROP COLUMN lat;
ALTER TABLE sites DROP CONSTRAINT sites_pin_chk, DROP COLUMN lng, DROP COLUMN lat;
