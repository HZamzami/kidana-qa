# Architecture

A server-rendered Go application. HTML comes from templ components; HTMX swaps
fragments for interactions (filters, autosave, uploads); Alpine handles purely
local UI state (inspection stepper, live score preview, menus, signature pad,
photo drawing, offline queue). There is no SPA and no public API: work orders
come in by hand or Excel, since the team only enters the jobs it checks.

```
cmd/server/            main: config → db pool → migrations → first admin → scheduler + HTTP server
cmd/seed/              dummy data for development (`just seed`), never in production
internal/
  config/              environment variables (12-factor), incl. optional OIDC
  i18n/                UI language: Arabic source strings → English catalog (gettext style)
  domain/              business rules, no I/O: scoring, acceptance, verdict, finding workflow,
                       SLA, next step, incidents, trends, scorecards, diffs, insights, labels
  db/
    migrations/        goose SQL migrations (embedded, run at startup)
    queries/           SQL for sqlc
    gen/               sqlc output (generated, committed)
  dates/               dd/mm/yyyy + Umm al-Qura Hijri formatting (display only)
  auth/                argon2id passwords, login rate limiter, TOTP, recovery codes, tokens
  storage/             photo storage interface + local disk implementation
  excel/               export workbook, work order import template and parsing
  appctx/              request context values shared by web and views (user, flash, path)
  views/               templ components (pages, partials, components)
  web/                 routes, middleware, handlers
web/
  styles/input.css     Tailwind v4 source with Kidana brand tokens (@theme)
  static/              fonts, logos, icons, vendored htmx + Alpine (CSP build), app.js,
                       sw.js (service worker), manifest.webmanifest, built app.css
```

## Domain model

```
work_orders (type PM|CM|EM|PdM, maximo_ref, site, system = المنظومة, asset_group = مجموعة الأصل,
             asset_id → assets, contractor, priority normal|high|emergency, reported_on, planned_date = due date)
            1──* inspections (stage during|after, attempt n, template version, lat/lng) 1──* inspection_items
            1──* findings (status open|in_progress|closed, root cause, owner, repeat_of)
            1──* inspection_assignments (stage, named assignee, reason manual|reinspection)
incidents (kind near_miss|lta, has_injury, optional work_order, site, contractor or contractor_name,
           event/injury/body part codes (+ «أخرى» text), risk, days_lost, status open|closed, closing note)
            1──* incident_witnesses (name, phone) · 1──* incident_external_reports (issuer, no, date, file)
            1──* findings (corrective actions)
violation_records (محضر إثبات حالة, ref MHD-yyyy-nnnn, optional finding/work order, status draft|signed,
           rep_refused + reason) 1──* violation_record_witnesses
inspections / findings / incidents / drills / records 1──* attachments (photos: lat/lng, annotated_of; drill phase)
work_orders 1──* signatures (purpose inspector|contractor_rep|quality_approval|record_inspector|record_rep,
            inspection_id, method, reservations (تحفظات, sealed with the payload), payload envelope,
            content_hash, seal, verify_code, revoked_at/reason)
sites: the four fixed places (منى, عرفات, مزدلفة, حمى المشاعر), no pins; inspections: the inspector's GPS fix
checklist_templates (family_id, version within family, active, optional asset group, sop/sop_en)
            1──* template_criteria (weight, critical, guidance/guidance_en = «كيف أتحقق؟»)
            *──* systems via checklist_template_systems (scope; none = general)
            A new inspection uses the most specific active list: asset group, then system, then general.
            Migration 00036 gives each SOP asset group its own pair of lists.
drill_scenarios (fault type, target system, description/method/mitigation, measure_method, pass_mark,
        needs_power/needs_water/water_point) 1──* drill_criteria (pos, label, expected, guidance, weight, active)
drill_plans (plan_no, drill type, owner, system, site + location, scenario, contractor, target_runs)
drills (ref FRD-yyyy-nnnn, scenario, plan, site, contractor or contractor_other, evaluator,
        status planned|draft|submitted, repeat_no, reported_at/arrived_at/restored_at, no_show, services,
        score, passed) 1──* drill_results (criterion_id, copied label/expected, result pass|partial|fail|na,
        reason, note) · attachments.drill_id/drill_pos/phase
utility_availability (power|water, site or all, water point or all, provider, available_from):
        the most specific row decides whether a drill that needs the service may start (domain.UtilityBlocks)
users (role admin|inspector|drill_evaluator|viewer; active_until; old contractor accounts stay inactive for history, lang, totp, session_version)
notifications · sla_targets · settings · audit_log
```

* **The during-work inspection is optional and can repeat** (several visits on
  long jobs). **The after-work inspection can repeat** (attempt 2, 3, …
  after a failure).
* Sites, systems (المنظومات), asset groups (مجموعات الأصول) and contractors are
  independent admin-managed lookup tables. Excel import creates missing names.
* `work_orders.status` is maintained by `refreshWorkOrderStatus` (web/service.go)
  using `domain.NextWOStatus`. It runs after every change that can affect
  acceptance: inspection submitted/re-opened/deleted, finding
  created/closed/re-opened/deleted, work order edited.
* Scores are computed by `domain.Evaluate` and stored on submit. The client's
  live score in `app.js` mirrors the formula for preview only.
* Every change is written to `audit_log`; edits record the fields that
  changed (`domain.Diff`) for the history screens.
* **Language**: middleware puts the language in the request context (cookie,
  then the user's choice, then Arabic). Templates wrap every string in
  `t(ctx, "…")`; `TestCatalogComplete` fails when an Arabic string in the code
  has no English entry in `internal/i18n/catalog_en.go`.
* **No contractor accounts**: contractors work in IBM Maximo; the team checks
  about 1% of jobs and shares results as records and scorecards (migration
  00016 removed the portal; 00017 removed in-app sampling).
* **Scheduler** (`web.RunScheduler`, hourly): due-soon and overdue reminders
  for findings; dedupe keys make reruns safe. Monthly reports are built on demand.
* **Offline**: `sw.js` keeps visited inspection/work order/task pages; `app.js`
  queues failed inspection saves in IndexedDB and replays them in order.
* **Signatures**: `domain/esign.go` builds the envelope and its canonical
  JSON (SHA-256 = content hash; HMAC with `SIGNING_KEY` = seal; verify code
  from the seal). `web/esign.go` checks images (PNG, size, not blank), seals and
  verifies; `web/esign_handlers.go` has the sign-off on submit,
  quality approval, saved signatures and `/verify`. Reopen and
  `refreshWorkOrderStatus` withdraw signatures that no longer hold.
* **Maps**: Leaflet (vendored in `web/static/vendor/leaflet`) with OSM tiles.
  Only GPS fixes are shown (nobody types coordinates); `app.js` keeps
  Leaflet objects outside Alpine's reactive state.
* **Safety incidents**: `domain/incidents.go` validates the report
  (conditional fields per kind), rates near-miss risk (`IncidentRisk`) and
  checks closing (`ValidateIncidentClose`). Coded lists are text checked
  against the `*Order` slices in `labels.go`, so they grow without a migration.
  `web/incident_handlers.go` lets staff write and contractors read (scoped).
  Reports are never sealed into signatures and never feed `NextWOStatus`. Only
  their corrective-action findings do.
* **Next step**: `domain.NextStep` turns a work order's state into one plain
  sentence and one action (the gold button on the work order page). Keep it in
  sync with `NextWOStatus` when the acceptance rules change.
* **Printing**: `/work-orders/{id}/print` and `/work-orders/print?<list filters>`
  render A4 records (`views/print.templ`, `web/print_handlers.go`). The list and
  the filtered print share `woFilter`, so a print always matches the screen. Data
  loads in four batch queries; `domain.WOVerdict` gives the overall result.
  The browser's print-to-PDF keeps Arabic shaping and the brand font, with no
  server-side PDF engine.

## Conventions

* **SQL first**: add a query to `internal/db/queries/*.sql`, then run `just gen`. Don't hand-write SQL in Go.
* **Schema changes**: run `just migration name`, then write Up and Down. Never edit a migration that has shipped.
* **Business rules** belong in `internal/domain` with table-driven tests. Handlers stay thin.
* **Arabic labels** for enum values live in `domain/labels.go` so the UI, Excel and reports agree.
* **Forms**: validate on the server and re-render with `422` and field errors. htmx swaps 422 responses (see `app.js`).
* **Alpine** runs in its CSP build, which has no `eval`. Register components with `Alpine.data()` in `web/static/js/app.js` and keep template expressions simple.
* **Security**: CSP blocks inline scripts. Go's `CrossOriginProtection` handles CSRF. Sessions are stored in Postgres (scs) with the token renewed on login. Uploads are type-sniffed and size-limited.
* **Brand**: use only the Kidana tokens from `input.css`. Per the brand rule, use lighter tints only, never darker shades. `fail` (muted brick) is the single colour added for semantics.

## Testing

* `internal/domain`, `internal/dates`, `internal/excel`, `internal/auth`, `internal/storage`: pure unit tests.
* `just ui-check`: a Playwright walkthrough of every screen and role (`scripts/ui_check.py`).
* `internal/web/*_test.go`: integration tests over real HTTP and Postgres (`TEST_DATABASE_URL`): auth, role guards, CSRF, the during → after → acceptance flow, language switch, 2FA and reset links, assignments and re-inspections, findings closed with evidence, field work (signatures, location, drawing), e-signatures (sealing, tampering, approval, revocation), site pins and inspection GPS, safety reports, insights and scoped checklists.

## Future extensions (designed for, not built)

* Email or WhatsApp notifications: add a sender next to `s.notify` (notifications already store a kind and parameters per reader).
* S3/MinIO photo storage: implement `storage.Store`.
* Server-side PDF via a Gotenberg container that renders `/reports/print` or `/work-orders/print` (for emailing records without a browser).
* A combined work-order score (during + after weighting) once the business defines it.
