-- +goose Up
-- When a user dismissed the "new here?" banner that points to the help page.
ALTER TABLE users ADD COLUMN onboarded_at timestamptz;
-- People who already use the app have found their way around.
UPDATE users SET onboarded_at = now();

-- +goose Down
ALTER TABLE users DROP COLUMN onboarded_at;
