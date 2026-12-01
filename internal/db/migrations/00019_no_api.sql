-- +goose Up
-- The work order API was for bulk-syncing every Maximo work order. The
-- quality team enters only the ones it checks (by hand or a small Excel),
-- so the API and its tokens are removed.
DROP TABLE api_tokens;

-- +goose Down
SELECT 'irreversible: API tokens were removed';
