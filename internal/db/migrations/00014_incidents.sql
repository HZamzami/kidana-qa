-- +goose Up
-- Safety incident reports on a work order: near misses (nobody hurt, but it
-- could have happened) and lost-time accidents (LTA: someone hurt and off work
-- for at least one shift). Optional and no-blame: they never change scores or
-- acceptance. Coded lists (event, injury, body part, factors) are plain text
-- validated in internal/domain so they can grow without a migration.

CREATE TYPE incident_kind   AS ENUM ('near_miss', 'lta');
CREATE TYPE incident_status AS ENUM ('open', 'investigating', 'closed');

CREATE TABLE incidents (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ref                 text             NOT NULL UNIQUE,          -- INC-2026-0001
    work_order_id       bigint           NOT NULL REFERENCES work_orders (id) ON DELETE CASCADE,
    inspection_id       bigint           REFERENCES inspections (id) ON DELETE SET NULL,
    stage               inspection_stage,                          -- where it was reported from, if any
    kind                incident_kind    NOT NULL,
    occurred_at         timestamptz      NOT NULL,
    location            text             NOT NULL DEFAULT '',
    event_type          text             NOT NULL,
    description         text             NOT NULL,
    -- near miss: worst likely outcome × likelihood of recurrence → risk
    potential_severity  text             NOT NULL DEFAULT '',
    likelihood          text             NOT NULL DEFAULT '',
    risk                text             NOT NULL DEFAULT '',
    -- LTA: the injured person and the injury
    person_name         text             NOT NULL DEFAULT '',
    employer            text             NOT NULL DEFAULT '',
    job_title           text             NOT NULL DEFAULT '',
    injury_type         text             NOT NULL DEFAULT '',
    body_part           text             NOT NULL DEFAULT '',
    treatment           text             NOT NULL DEFAULT '',
    days_lost           integer          CHECK (days_lost BETWEEN 0 AND 180),
    return_date         date,
    -- response and causes
    work_stopped        boolean          NOT NULL DEFAULT false,
    immediate_action    text             NOT NULL DEFAULT '',
    factors             text[]           NOT NULL DEFAULT '{}',
    witnesses           text             NOT NULL DEFAULT '',
    -- investigation
    status              incident_status  NOT NULL DEFAULT 'open',
    root_cause_category root_cause,
    root_cause          text             NOT NULL DEFAULT '',
    closure_note        text             NOT NULL DEFAULT '',
    closed_at           timestamptz,
    closed_by           bigint           REFERENCES users (id),
    reported_by         bigint           REFERENCES users (id),
    created_at          timestamptz      NOT NULL DEFAULT now(),
    updated_at          timestamptz      NOT NULL DEFAULT now()
);
CREATE INDEX incidents_wo_idx ON incidents (work_order_id);
CREATE INDEX incidents_occurred_idx ON incidents (occurred_at);

-- Corrective actions on an incident are findings.
ALTER TABLE findings ADD COLUMN incident_id bigint REFERENCES incidents (id) ON DELETE SET NULL;
CREATE INDEX findings_incident_idx ON findings (incident_id) WHERE incident_id IS NOT NULL;

-- Incident photos.
ALTER TABLE attachments ADD COLUMN incident_id bigint REFERENCES incidents (id) ON DELETE CASCADE;
CREATE INDEX attachments_incident_idx ON attachments (incident_id) WHERE incident_id IS NOT NULL;
ALTER TABLE attachments DROP CONSTRAINT attachments_check;
ALTER TABLE attachments ADD CONSTRAINT attachments_check
    CHECK (inspection_id IS NOT NULL OR finding_id IS NOT NULL OR incident_id IS NOT NULL);

-- +goose Down
DELETE FROM attachments WHERE inspection_id IS NULL AND finding_id IS NULL;
ALTER TABLE attachments DROP CONSTRAINT attachments_check;
ALTER TABLE attachments ADD CONSTRAINT attachments_check CHECK (inspection_id IS NOT NULL OR finding_id IS NOT NULL);
DROP INDEX attachments_incident_idx;
ALTER TABLE attachments DROP COLUMN incident_id;
DROP INDEX findings_incident_idx;
ALTER TABLE findings DROP COLUMN incident_id;
DROP TABLE incidents;
DROP TYPE incident_status;
DROP TYPE incident_kind;
