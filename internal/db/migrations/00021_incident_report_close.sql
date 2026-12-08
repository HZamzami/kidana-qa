-- +goose Up
-- Safety reports are a quick report and a close, not an investigation:
-- lost-time accidents are investigated by HSE in their own system, and the
-- reporter already picks the contributing factors on the form. The
-- "investigating" enum value stays (dropping it is costly) but is no longer
-- used. Days lost cover the return to work.
UPDATE incidents SET status = 'open' WHERE status = 'investigating';
ALTER TABLE incidents DROP COLUMN root_cause_category, DROP COLUMN root_cause, DROP COLUMN return_date;

-- +goose Down
ALTER TABLE incidents ADD COLUMN root_cause_category root_cause,
    ADD COLUMN root_cause text NOT NULL DEFAULT '', ADD COLUMN return_date date;
