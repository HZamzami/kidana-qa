-- +goose Up
-- Field feedback on الفرضيات (2026-12):
-- «خارج عن إرادة المقاول» is gone; those answers become «لا ينطبق» (both were
-- left out of the score, so no score changes). The enum value stays, unused.
UPDATE drill_results SET result = 'na', reason = '' WHERE result = 'external';

-- A contractor not in the system (named, never scored on a scorecard).
ALTER TABLE drills ADD COLUMN contractor_other text NOT NULL DEFAULT '';

-- Drill photos taken before or after the repair (as on the old form).
ALTER TABLE attachments ADD COLUMN phase text NOT NULL DEFAULT ''
    CHECK (phase IN ('', 'before', 'after'));

-- +goose Down
ALTER TABLE attachments DROP COLUMN phase;
ALTER TABLE drills DROP COLUMN contractor_other;
