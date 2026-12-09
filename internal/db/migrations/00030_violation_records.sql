-- +goose Up
-- محضر إثبات حالة: a formal, signed record of a serious violation found on a
-- work order (usually from a critical finding). The inspector and the
-- contractor's representative sign it; the representative may add
-- reservations or be recorded as refusing to sign, with the reason.
CREATE TABLE violation_records (
    id                   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ref                  text        NOT NULL UNIQUE,           -- MHD-2026-0001
    work_order_id        bigint      NOT NULL REFERENCES work_orders (id) ON DELETE CASCADE,
    finding_id           bigint      REFERENCES findings (id) ON DELETE SET NULL,
    site_id              bigint      NOT NULL REFERENCES sites (id),
    location             text        NOT NULL DEFAULT '',
    contractor_id        bigint      REFERENCES contractors (id) ON DELETE SET NULL,
    occurred_at          timestamptz NOT NULL,
    violation_type       text        NOT NULL,
    violation_type_other text        NOT NULL DEFAULT '',
    description          text        NOT NULL,
    action_required      text        NOT NULL DEFAULT '',
    status               text        NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'signed')),
    rep_refused_reason   text        NOT NULL DEFAULT '',       -- set when the rep did not sign
    signed_at            timestamptz,
    created_by           bigint      REFERENCES users (id),
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX violation_records_wo_idx ON violation_records (work_order_id);
CREATE INDEX violation_records_finding_idx ON violation_records (finding_id) WHERE finding_id IS NOT NULL;

CREATE TABLE violation_record_witnesses (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    record_id bigint  NOT NULL REFERENCES violation_records (id) ON DELETE CASCADE,
    pos       integer NOT NULL,
    name      text    NOT NULL,
    phone     text    NOT NULL DEFAULT ''
);
CREATE INDEX violation_record_witnesses_idx ON violation_record_witnesses (record_id, pos);

ALTER TABLE attachments ADD COLUMN violation_record_id bigint REFERENCES violation_records (id) ON DELETE CASCADE;
CREATE INDEX attachments_violation_record_idx ON attachments (violation_record_id) WHERE violation_record_id IS NOT NULL;
ALTER TABLE attachments DROP CONSTRAINT attachments_check;
ALTER TABLE attachments ADD CONSTRAINT attachments_check
    CHECK (inspection_id IS NOT NULL OR finding_id IS NOT NULL OR incident_id IS NOT NULL OR drill_id IS NOT NULL
           OR violation_record_id IS NOT NULL);

ALTER TABLE signatures ADD COLUMN violation_record_id bigint REFERENCES violation_records (id) ON DELETE CASCADE;
ALTER TABLE signatures DROP CONSTRAINT signatures_purpose_check;
ALTER TABLE signatures ADD CONSTRAINT signatures_purpose_check
    CHECK (purpose IN ('inspector', 'contractor_rep', 'quality_approval', 'record_inspector', 'record_rep'));
ALTER TABLE signatures ADD CONSTRAINT signatures_record_check
    CHECK ((purpose IN ('record_inspector', 'record_rep')) = (violation_record_id IS NOT NULL));
CREATE UNIQUE INDEX signatures_active_record_uq ON signatures (violation_record_id, purpose)
    WHERE revoked_at IS NULL AND violation_record_id IS NOT NULL;

-- +goose Down
DROP INDEX signatures_active_record_uq;
ALTER TABLE signatures DROP CONSTRAINT signatures_record_check;
DELETE FROM signatures WHERE violation_record_id IS NOT NULL;
ALTER TABLE signatures DROP CONSTRAINT signatures_purpose_check;
ALTER TABLE signatures ADD CONSTRAINT signatures_purpose_check
    CHECK (purpose IN ('inspector', 'contractor_rep', 'quality_approval'));
ALTER TABLE signatures DROP COLUMN violation_record_id;
DELETE FROM attachments WHERE violation_record_id IS NOT NULL;
ALTER TABLE attachments DROP CONSTRAINT attachments_check;
ALTER TABLE attachments ADD CONSTRAINT attachments_check
    CHECK (inspection_id IS NOT NULL OR finding_id IS NOT NULL OR incident_id IS NOT NULL OR drill_id IS NOT NULL);
DROP INDEX attachments_violation_record_idx;
ALTER TABLE attachments DROP COLUMN violation_record_id;
DROP TABLE violation_record_witnesses;
DROP TABLE violation_records;
