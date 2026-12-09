-- +goose Up
-- Weighted فرضيات (2026-12): each معيار has a weight (a scenario's add up to
-- 100), guidance on how to check it, and can be retired; each scenario has
-- its own pass mark and «طريقة اختبار معايير القياس». «تم جزئياً» earns half.
ALTER TYPE drill_outcome ADD VALUE IF NOT EXISTS 'partial' BEFORE 'fail';

ALTER TABLE drill_criteria
    ADD COLUMN weight     double precision NOT NULL DEFAULT 0 CHECK (weight >= 0 AND weight <= 100),
    ADD COLUMN guidance   text        NOT NULL DEFAULT '',
    ADD COLUMN active     boolean     NOT NULL DEFAULT true,
    ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now();
-- Existing criteria share their scenario's 100 equally (scores don't move).
UPDATE drill_criteria c SET weight = round((100.0 / n.cnt)::numeric, 2)
FROM (SELECT scenario_id, count(*) AS cnt FROM drill_criteria GROUP BY scenario_id) n
WHERE n.scenario_id = c.scenario_id;
-- The last criterion takes the rounding remainder, so each scenario sums to 100.
UPDATE drill_criteria c SET weight = round((c.weight + 100 - t.total)::numeric, 2)
FROM (SELECT scenario_id, sum(weight) AS total, max(pos) AS last FROM drill_criteria GROUP BY scenario_id) t
WHERE t.scenario_id = c.scenario_id AND c.pos = t.last;
-- Reordering in place swaps positions within one transaction.
ALTER TABLE drill_criteria DROP CONSTRAINT drill_criteria_scenario_id_pos_key;
ALTER TABLE drill_criteria ADD CONSTRAINT drill_criteria_scenario_id_pos_key
    UNIQUE (scenario_id, pos) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE drill_scenarios
    ADD COLUMN pass_mark      double precision NOT NULL DEFAULT 70 CHECK (pass_mark >= 1 AND pass_mark <= 100),
    ADD COLUMN measure_method text NOT NULL DEFAULT '';

-- A run's result points at the library criterion, so a weight change can
-- recalculate it (the copied label stays as the fallback text).
ALTER TABLE drill_results ADD COLUMN criterion_id bigint REFERENCES drill_criteria (id) ON DELETE SET NULL;
UPDATE drill_results r SET criterion_id = c.id
FROM drills d, drill_criteria c
WHERE d.id = r.drill_id AND c.scenario_id = d.scenario_id AND c.pos = r.pos;
CREATE INDEX drill_results_criterion_idx ON drill_results (criterion_id);

-- +goose Down
DROP INDEX drill_results_criterion_idx;
ALTER TABLE drill_results DROP COLUMN criterion_id;
ALTER TABLE drill_scenarios DROP COLUMN pass_mark, DROP COLUMN measure_method;
ALTER TABLE drill_criteria DROP CONSTRAINT drill_criteria_scenario_id_pos_key;
ALTER TABLE drill_criteria ADD CONSTRAINT drill_criteria_scenario_id_pos_key UNIQUE (scenario_id, pos);
ALTER TABLE drill_criteria DROP COLUMN weight, DROP COLUMN guidance, DROP COLUMN active, DROP COLUMN updated_at;
UPDATE drill_results SET result = 'fail' WHERE result = 'partial';
