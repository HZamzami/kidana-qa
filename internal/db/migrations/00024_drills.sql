-- +goose Up
-- الفرضيات: unannounced drills that test how a contractor responds to a staged
-- fault (arrival time, tools, safety, competence). Kept apart from the quality
-- inspections: no work order, never part of inspection scores or acceptance.

-- The scenario library: one row per fault type, run as often as needed at any
-- site (the old system copied each scenario once per planned run).
CREATE TABLE drill_scenarios (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name                text        NOT NULL UNIQUE,   -- نوع العطل
    target_system       text        NOT NULL DEFAULT '', -- النظام المستهدف (الكهرباء، المياه…)
    system_id           bigint      REFERENCES systems (id), -- المنظومة, optional default
    description         text        NOT NULL DEFAULT '', -- وصف السيناريو
    method              text        NOT NULL DEFAULT '', -- طريقة الاختبار
    mitigation          text        NOT NULL DEFAULT '', -- خطة التخفيف
    target_response_min integer     CHECK (target_response_min > 0),
    active              boolean     NOT NULL DEFAULT true,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE drill_criteria (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    scenario_id bigint  NOT NULL REFERENCES drill_scenarios (id) ON DELETE CASCADE,
    pos         integer NOT NULL,
    label       text    NOT NULL,
    expected    text    NOT NULL DEFAULT '', -- النتيجة المتوقعة
    UNIQUE (scenario_id, pos)
);

CREATE TYPE drill_status AS ENUM ('planned', 'draft', 'submitted');

-- One run of a scenario: the فرضية.
CREATE TABLE drills (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ref           text         NOT NULL UNIQUE,  -- FRD-2026-0001
    scenario_id   bigint       NOT NULL REFERENCES drill_scenarios (id),
    site_id       bigint       NOT NULL REFERENCES sites (id),
    location      text         NOT NULL DEFAULT '',
    system_id     bigint       REFERENCES systems (id),
    contractor_id bigint       REFERENCES contractors (id),
    consultant    text         NOT NULL DEFAULT '',
    status        drill_status NOT NULL DEFAULT 'draft',
    repeat_no     integer      NOT NULL DEFAULT 1, -- nth run of this scenario at this site
    evaluator_id  bigint       REFERENCES users (id),
    planned_by    bigint       REFERENCES users (id),
    planned_on    date,
    ticket_no     text         NOT NULL DEFAULT '', -- رقم البلاغ (Maximo)
    asset_code    text         NOT NULL DEFAULT '', -- رقم اللاصق المعدني
    parties       text[]       NOT NULL DEFAULT '{}',
    services      text         NOT NULL DEFAULT '' CHECK (services IN ('', 'both', 'power', 'water', 'none')),
    reported_at   timestamptz,  -- the contractor was told
    arrived_at    timestamptz,  -- their team arrived
    restored_at   timestamptz,  -- service was back
    no_show       boolean      NOT NULL DEFAULT false,
    note          text         NOT NULL DEFAULT '',
    score         double precision,
    passed        boolean,
    lat           double precision,
    lng           double precision,
    accuracy      real,
    started_at    timestamptz,
    submitted_at  timestamptz,
    created_by    bigint       REFERENCES users (id),
    created_at    timestamptz  NOT NULL DEFAULT now(),
    updated_at    timestamptz  NOT NULL DEFAULT now(),
    CHECK (arrived_at IS NULL OR reported_at IS NULL OR arrived_at >= reported_at),
    CHECK (restored_at IS NULL OR arrived_at IS NULL OR restored_at >= arrived_at)
);
CREATE INDEX drills_evaluator_idx  ON drills (evaluator_id, status);
CREATE INDEX drills_contractor_idx ON drills (contractor_id, submitted_at);
CREATE INDEX drills_submitted_idx  ON drills (submitted_at);

CREATE TYPE drill_outcome AS ENUM ('pass', 'fail', 'na', 'external');

-- Each criterion's result. Label and expected result are copies, so editing
-- the library later never rewrites a past فرضية.
CREATE TABLE drill_results (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    drill_id bigint       NOT NULL REFERENCES drills (id) ON DELETE CASCADE,
    pos      integer      NOT NULL,
    label    text         NOT NULL,
    expected text         NOT NULL DEFAULT '',
    result   drill_outcome,
    reason   text         NOT NULL DEFAULT '',
    note     text         NOT NULL DEFAULT '',
    UNIQUE (drill_id, pos)
);

ALTER TABLE attachments ADD COLUMN drill_id bigint REFERENCES drills (id) ON DELETE CASCADE,
    ADD COLUMN drill_pos integer;
CREATE INDEX attachments_drill_idx ON attachments (drill_id) WHERE drill_id IS NOT NULL;
ALTER TABLE attachments DROP CONSTRAINT attachments_check;
ALTER TABLE attachments ADD CONSTRAINT attachments_check
    CHECK (inspection_id IS NOT NULL OR finding_id IS NOT NULL OR incident_id IS NOT NULL OR drill_id IS NOT NULL);

-- فرضيات become the fifth part of the contractor score.
UPDATE settings SET value = '{"after":35,"during":15,"sla":15,"findings":15,"drills":20}'
WHERE key = 'scorecard_weights';

-- +goose Down
UPDATE settings SET value = '{"after":40,"during":20,"sla":20,"findings":20}' WHERE key = 'scorecard_weights';
DELETE FROM attachments WHERE drill_id IS NOT NULL;
ALTER TABLE attachments DROP CONSTRAINT attachments_check;
ALTER TABLE attachments ADD CONSTRAINT attachments_check
    CHECK (inspection_id IS NOT NULL OR finding_id IS NOT NULL OR incident_id IS NOT NULL);
ALTER TABLE attachments DROP COLUMN drill_pos, DROP COLUMN drill_id;
DROP TABLE drill_results, drills, drill_criteria, drill_scenarios;
DROP TYPE drill_outcome, drill_status;
