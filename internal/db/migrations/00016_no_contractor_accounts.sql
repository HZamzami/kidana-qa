-- +goose Up
-- Contractors work in IBM Maximo; the quality team checks about 1% of jobs and
-- shares results as signed records and scorecards. The contractor portal
-- (accounts, responding to findings, signing remotely) is removed. Contractors
-- stay as an entity (work orders, scorecards).

-- Old contractor accounts can no longer sign in; they stay to name who did
-- what in the history.
UPDATE users SET active = false WHERE role = 'contractor';

-- Findings waiting for verification go back to open; the old response text
-- stays on the record as history.
UPDATE findings SET status = 'open' WHERE status = 'responded';

-- Findings owned by a contractor account keep a plain owner name.
UPDATE findings f SET owner = u.name FROM users u WHERE u.id = f.owner_user_id AND f.owner = '';
ALTER TABLE findings DROP COLUMN owner_user_id;

-- Remote signing requests go; signatures already made stay sealed.
DROP TABLE signature_requests;

-- +goose Down
SELECT 'irreversible: contractor portal data was removed';
