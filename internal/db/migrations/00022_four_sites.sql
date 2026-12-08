-- +goose Up
-- Kidana works in four places: منى, عرفات, مزدلفة and حمى المشاعر (the area
-- around the holy sites, "External" in English). Work and assets recorded at
-- any other site move to حمى المشاعر, and the other sites are removed.
-- Site map pins go too: nobody needs to type coordinates for a site; each
-- inspection still records where the inspector actually was.
INSERT INTO sites (name, name_en, sort) VALUES ('حمى المشاعر', 'External', 4)
ON CONFLICT (name) DO NOTHING;
INSERT INTO sites (name, name_en, sort) VALUES ('منى', 'Mina', 1), ('عرفات', 'Arafat', 2), ('مزدلفة', 'Muzdalifah', 3)
ON CONFLICT (name) DO NOTHING;
UPDATE sites s SET name_en = v.en, sort = v.sort, active = true FROM (VALUES
    ('منى', 'Mina', 1), ('عرفات', 'Arafat', 2), ('مزدلفة', 'Muzdalifah', 3), ('حمى المشاعر', 'External', 4)
) AS v(ar, en, sort) WHERE s.name = v.ar;

UPDATE work_orders SET site_id = (SELECT id FROM sites WHERE name = 'حمى المشاعر')
WHERE site_id NOT IN (SELECT id FROM sites WHERE name IN ('منى', 'عرفات', 'مزدلفة', 'حمى المشاعر'));
UPDATE assets SET site_id = (SELECT id FROM sites WHERE name = 'حمى المشاعر')
WHERE site_id NOT IN (SELECT id FROM sites WHERE name IN ('منى', 'عرفات', 'مزدلفة', 'حمى المشاعر'));
DELETE FROM sites WHERE name NOT IN ('منى', 'عرفات', 'مزدلفة', 'حمى المشاعر');

ALTER TABLE sites DROP CONSTRAINT IF EXISTS sites_pin_chk, DROP COLUMN lat, DROP COLUMN lng;

-- +goose Down
ALTER TABLE sites ADD COLUMN lat double precision, ADD COLUMN lng double precision;
