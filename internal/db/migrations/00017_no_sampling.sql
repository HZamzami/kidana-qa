-- +goose Up
-- The quality team picks the work orders to check in Maximo (about 1 in 100)
-- and a supervisor assigns them, so in-app sampling rules and the open
-- "anyone can take it" pool are removed. Manual and re-inspection
-- assignments stay; old sampled ones keep their reason for history.
UPDATE inspection_assignments SET status = 'cancelled', done_at = now()
WHERE status = 'open' AND assignee_id IS NULL;
DROP TABLE sampling_rules;

-- +goose Down
SELECT 'irreversible: sampling rules were removed';
