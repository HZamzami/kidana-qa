-- +goose Up
-- Safety reports, second round of field feedback:
--  * A report no longer needs a work order. It carries its own site, system
--    and contractor (or the name of one not in the system); the work order is
--    an optional link, and deleting it keeps the report.
--  * LTA means time was lost, with or without an injury: has_injury.
--  * Treatment is first aid or transfer to a hospital or clinic.
--  * The injured person's phone; «أخرى» texts.
--  * Witnesses become rows with a phone each.
--  * Section 5: external reports (police, civil defence…) with a file.
ALTER TABLE incidents
    ALTER COLUMN work_order_id DROP NOT NULL,
    ADD COLUMN site_id           bigint REFERENCES sites (id),
    ADD COLUMN system_id         bigint REFERENCES systems (id) ON DELETE SET NULL,
    ADD COLUMN contractor_id     bigint REFERENCES contractors (id) ON DELETE SET NULL,
    ADD COLUMN contractor_name   text    NOT NULL DEFAULT '',
    ADD COLUMN has_injury        boolean NOT NULL DEFAULT false,
    ADD COLUMN person_phone      text    NOT NULL DEFAULT '',
    ADD COLUMN event_type_other  text    NOT NULL DEFAULT '',
    ADD COLUMN employer_other    text    NOT NULL DEFAULT '',
    ADD COLUMN injury_type_other text    NOT NULL DEFAULT '',
    ADD COLUMN factors_other     text    NOT NULL DEFAULT '';

UPDATE incidents n SET site_id = w.site_id, system_id = w.system_id, contractor_id = w.contractor_id
FROM work_orders w WHERE w.id = n.work_order_id;
UPDATE incidents SET has_injury = true WHERE kind = 'lta';
UPDATE incidents SET treatment = 'transfer' WHERE treatment IN ('clinic', 'hospital');
ALTER TABLE incidents ALTER COLUMN site_id SET NOT NULL;
ALTER TABLE incidents DROP CONSTRAINT incidents_work_order_id_fkey;
ALTER TABLE incidents ADD CONSTRAINT incidents_work_order_id_fkey
    FOREIGN KEY (work_order_id) REFERENCES work_orders (id) ON DELETE SET NULL;
CREATE INDEX incidents_site_idx ON incidents (site_id);

CREATE TABLE incident_witnesses (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    incident_id bigint  NOT NULL REFERENCES incidents (id) ON DELETE CASCADE,
    pos         integer NOT NULL,
    name        text    NOT NULL,
    phone       text    NOT NULL DEFAULT ''
);
CREATE INDEX incident_witnesses_incident_idx ON incident_witnesses (incident_id, pos);
INSERT INTO incident_witnesses (incident_id, pos, name)
SELECT id, 1, witnesses FROM incidents WHERE btrim(witnesses) <> '';
ALTER TABLE incidents DROP COLUMN witnesses;

CREATE TABLE incident_external_reports (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    incident_id  bigint      NOT NULL REFERENCES incidents (id) ON DELETE CASCADE,
    issuer       text        NOT NULL,
    issuer_other text        NOT NULL DEFAULT '',
    report_no    text        NOT NULL DEFAULT '',
    report_date  date,
    note         text        NOT NULL DEFAULT '',
    created_by   bigint      REFERENCES users (id),
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX incident_external_reports_incident_idx ON incident_external_reports (incident_id);

-- The file of an external report; incident_id is set too, so the existing
-- check holds and deleting the report deletes it.
ALTER TABLE attachments ADD COLUMN external_report_id bigint REFERENCES incident_external_reports (id) ON DELETE CASCADE;
CREATE INDEX attachments_external_report_idx ON attachments (external_report_id) WHERE external_report_id IS NOT NULL;
ALTER TABLE attachments DROP CONSTRAINT attachments_kind_check;
ALTER TABLE attachments ADD CONSTRAINT attachments_kind_check CHECK (kind IN ('photo', 'signature', 'document'));

-- +goose Down
DELETE FROM attachments WHERE kind = 'document';
ALTER TABLE attachments DROP CONSTRAINT attachments_kind_check;
ALTER TABLE attachments ADD CONSTRAINT attachments_kind_check CHECK (kind IN ('photo', 'signature'));
DROP INDEX attachments_external_report_idx;
ALTER TABLE attachments DROP COLUMN external_report_id;
DROP TABLE incident_external_reports;
ALTER TABLE incidents ADD COLUMN witnesses text NOT NULL DEFAULT '';
UPDATE incidents n SET witnesses = coalesce((
    SELECT string_agg(w.name || CASE WHEN w.phone <> '' THEN ' ' || w.phone ELSE '' END, '، ' ORDER BY w.pos)
    FROM incident_witnesses w WHERE w.incident_id = n.id), '');
DROP TABLE incident_witnesses;
DELETE FROM incidents WHERE work_order_id IS NULL;
ALTER TABLE incidents DROP CONSTRAINT incidents_work_order_id_fkey;
ALTER TABLE incidents ADD CONSTRAINT incidents_work_order_id_fkey
    FOREIGN KEY (work_order_id) REFERENCES work_orders (id) ON DELETE CASCADE;
ALTER TABLE incidents ALTER COLUMN work_order_id SET NOT NULL;
UPDATE incidents SET treatment = 'hospital' WHERE treatment = 'transfer';
DROP INDEX incidents_site_idx;
ALTER TABLE incidents
    DROP COLUMN site_id, DROP COLUMN system_id, DROP COLUMN contractor_id, DROP COLUMN contractor_name,
    DROP COLUMN has_injury, DROP COLUMN person_phone, DROP COLUMN event_type_other, DROP COLUMN employer_other,
    DROP COLUMN injury_type_other, DROP COLUMN factors_other;
