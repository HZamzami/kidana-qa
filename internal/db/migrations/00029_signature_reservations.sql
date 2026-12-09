-- +goose Up
-- The contractor's representative may write reservations (تحفظات) when
-- signing. They are part of the sealed record.
ALTER TABLE signatures ADD COLUMN reservations text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE signatures DROP COLUMN reservations;
