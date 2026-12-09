-- +goose Up
-- «أخرى» as a root cause now says what the other cause is.
ALTER TABLE findings ADD COLUMN root_cause_other text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE findings DROP COLUMN root_cause_other;
