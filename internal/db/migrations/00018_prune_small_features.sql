-- +goose Up
-- Saved filter views (the lists' quick tabs cover the common views) and
-- stored monthly report runs (the report is built on demand) are removed.
DROP TABLE saved_views;
DROP TABLE report_runs;

-- +goose Down
SELECT 'irreversible: saved views and report runs were removed';
