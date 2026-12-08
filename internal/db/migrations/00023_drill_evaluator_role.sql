-- +goose Up
-- الفرضيات: seasonal evaluators who only run contractor response drills, and
-- an optional end date so seasonal accounts switch themselves off.
ALTER TYPE user_role ADD VALUE IF NOT EXISTS 'drill_evaluator';
ALTER TABLE users ADD COLUMN active_until date;

-- +goose Down
ALTER TABLE users DROP COLUMN active_until;
