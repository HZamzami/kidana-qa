-- +goose Up
-- Typing coordinates for every work order and asset was a burden nobody
-- needed. The inspection's own GPS fix records where the inspector was;
-- site pins stay as the reference on its map.
ALTER TABLE work_orders DROP COLUMN lat, DROP COLUMN lng;
ALTER TABLE assets DROP COLUMN lat, DROP COLUMN lng;

-- +goose Down
ALTER TABLE work_orders ADD COLUMN lat double precision, ADD COLUMN lng double precision;
ALTER TABLE assets ADD COLUMN lat double precision, ADD COLUMN lng double precision;
