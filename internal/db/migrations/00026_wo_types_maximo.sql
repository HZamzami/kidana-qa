-- +goose Up
-- Maintenance is one of four kinds: preventive (PM), corrective (CM, the old
-- "WO"), emergency (EM) and predictive (PdM). Renaming keeps existing rows.
-- maximo_ref holds the matching IBM Maximo number when the job has one.
ALTER TYPE wo_type RENAME VALUE 'WO' TO 'CM';
ALTER TYPE wo_type ADD VALUE IF NOT EXISTS 'EM';
ALTER TYPE wo_type ADD VALUE IF NOT EXISTS 'PdM';
ALTER TABLE work_orders ADD COLUMN maximo_ref text NOT NULL DEFAULT '';
CREATE INDEX work_orders_maximo_idx ON work_orders (lower(maximo_ref)) WHERE maximo_ref <> '';

-- +goose Down
DROP INDEX IF EXISTS work_orders_maximo_idx;
ALTER TABLE work_orders DROP COLUMN maximo_ref;
UPDATE work_orders SET type = 'CM' WHERE type::text IN ('EM', 'PdM');
ALTER TYPE wo_type RENAME VALUE 'CM' TO 'WO';
