-- +goose Up
-- توفر الخدمات (Hajj season): power reaches every site on one date; water
-- by point and provider. A فرضية that needs a service can't be started or
-- sent before it is available. Dates start empty (= not set yet).
CREATE TABLE utility_availability (
    id             bigserial PRIMARY KEY,
    utility        text        NOT NULL CHECK (utility IN ('power', 'water')),
    site_id        bigint      REFERENCES sites (id) ON DELETE CASCADE,  -- NULL = every site
    water_point    text        NOT NULL DEFAULT ''                       -- '' = every point
                   CHECK (water_point IN ('', 'mist', 'drinking', 'coolers', 'tents', 'towers', 'other')),
    provider       text        NOT NULL DEFAULT '',
    available_from date,
    note           text        NOT NULL DEFAULT '',
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CHECK (utility = 'water' OR water_point = '')
);
CREATE UNIQUE INDEX utility_availability_uq ON utility_availability (utility, COALESCE(site_id, 0), water_point);

-- The providers as the team gave them (2026-12); edit them in the settings.
INSERT INTO utility_availability (utility, site_id, water_point, provider, note) VALUES
    ('power', NULL, '', '', ''),
    ('water', NULL, '', 'شركة المياه الوطنية', ''),
    ('water', NULL, 'mist', 'فقيه', '');
INSERT INTO utility_availability (utility, site_id, water_point, provider, note)
SELECT 'water', s.id, x.point, x.provider, x.note
FROM (VALUES ('مزدلفة', 'drinking', 'فقيه', ''),
             ('عرفات', 'drinking', 'فقيه', ''),
             ('منى', 'drinking', 'الأمير متعب', ''),
             ('منى', 'coolers', 'الأمير متعب', ''),
             ('مزدلفة', 'coolers', 'شركة المياه الوطنية', 'برادات مسار المشاة (كدانة)')) AS x (site, point, provider, note)
JOIN sites s ON s.name = x.site;

ALTER TABLE drill_scenarios
    ADD COLUMN needs_power boolean NOT NULL DEFAULT false,
    ADD COLUMN needs_water boolean NOT NULL DEFAULT false,
    ADD COLUMN water_point text NOT NULL DEFAULT ''
        CHECK (water_point IN ('', 'mist', 'drinking', 'coolers', 'tents', 'towers', 'other'));
-- The library: what each scenario needs to be run.
UPDATE drill_scenarios SET needs_power = true
WHERE name IN ('انقطاع الكهرباء كلي', 'انقطاع كهرباء جزئي', 'التماس كهربائي', 'عطل في الإضاءة',
               'تلف أو فقدان باب لوحة التوزيع الكهربائية', 'تعطل السلالم الكهربائية', 'تعطل مصعد',
               'عطل تكييف (فريون)', 'عطل تكييف (صحراوي)', 'تعطل مراوح الرذاذ', 'عطل في أعمدة الرذاذ',
               'مواقد الطبخ', 'عطل رشاشات الحريق');
UPDATE drill_scenarios SET needs_water = true, water_point = 'mist'
WHERE name IN ('عطل في أعمدة الرذاذ', 'تعطل مراوح الرذاذ');
UPDATE drill_scenarios SET needs_water = true
WHERE name IN ('تسريب مياه', 'انقطاع مياه', 'عطل رشاشات الحريق', 'عطل تكييف (صحراوي)', 'طفح صرف صحي');

-- +goose Down
ALTER TABLE drill_scenarios DROP COLUMN needs_power, DROP COLUMN needs_water, DROP COLUMN water_point;
DROP TABLE utility_availability;
