-- +goose Up
-- خطط الفرضيات (2026-12): the old drill sheet's rows, each a scenario to run
-- at a place with a contractor and a target number of runs. A drill started
-- from a plan counts towards it.
CREATE TABLE drill_plans (
    id               bigserial PRIMARY KEY,
    plan_no          integer     NOT NULL UNIQUE CHECK (plan_no > 0), -- رقم الفرضية
    drill_type       text        NOT NULL DEFAULT '',                -- نوع الفرضية
    owner_sector     text        NOT NULL DEFAULT '',                -- القطاع المالك
    owner_department text        NOT NULL DEFAULT '',                -- الإدارة المالكة
    system_id        bigint      REFERENCES systems (id) ON DELETE SET NULL, -- القسم/المنظومة
    site_id          bigint      REFERENCES sites (id) ON DELETE SET NULL,
    location         text        NOT NULL DEFAULT '',
    scenario_id      bigint      NOT NULL REFERENCES drill_scenarios (id) ON DELETE RESTRICT, -- نوع العطل
    contractor_id    bigint      REFERENCES contractors (id) ON DELETE SET NULL,
    contractor_other text        NOT NULL DEFAULT '',
    consultant       text        NOT NULL DEFAULT '',
    target_runs      integer     NOT NULL DEFAULT 1 CHECK (target_runs BETWEEN 0 AND 100),
    active           boolean     NOT NULL DEFAULT true,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX drill_plans_scenario_idx ON drill_plans (scenario_id);

ALTER TABLE drills ADD COLUMN plan_id bigint REFERENCES drill_plans (id) ON DELETE SET NULL;
CREATE INDEX drills_plan_idx ON drills (plan_id) WHERE plan_id IS NOT NULL;

-- +goose Down
ALTER TABLE drills DROP COLUMN plan_id;
DROP TABLE drill_plans;
