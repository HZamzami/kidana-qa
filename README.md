# Kidana Quality — نظام جودة الصيانة

Quality system for Kidana's maintenance work orders. Every work order can be
inspected at two stages:

| Stage | Arabic | When | Checks |
|---|---|---|---|
| **During the work** | فحص أثناء التنفيذ | A Kidana inspector goes with the contractor **while the work is done** | Safety and permits (PPE, LOTO, PTW, risk assessment, **critical**), the approved procedure, approved materials, technician competence and calibrated instruments, protection of the site and environment, arrival/response time |
| **After the work** | فحص بعد التنفيذ | **After** the work is finished | Functional test after maintenance (**critical**), safe return to service (**critical**), checklist and readings, workmanship, site cleanliness, documentation and WO closed in the CMMS |

The business never calls these "QA"/"QC"; use the Arabic names above (short
form: «أثناء التنفيذ» / «بعد التنفيذ»).

Non-conformities become **findings** (ملاحظات) with a corrective action, owner
and due date. A work order is **accepted** automatically when its latest
after-work inspection passes and it has no open findings.

Each work order records a **المنظومة** (e.g. منشأة الجمرات، أبراج كدانة) and a
**مجموعة الأصل** (e.g. المبردات، المضخات). Both are admin-managed lists, as are
sites and contractors. Priority is عادي، عالي or طارئ. The type is PM
(وقائية), CM (تصحيحية), EM (طارئة) or PdM (تنبؤية), with the Maximo number
when there is one.

The checks above are the general lists. Each asset group from the Mina SOPs
(SOP-MIN-ELEC/MECH/HVAC/FIRE/CIVL) has its own during-work and after-work
list built from its SOP: the SOP's maintenance steps during the work, and a
test against its section 14 acceptance values afterwards. Every item carries
«كيف أتحقق؟» guidance. Groups with no SOP follow NFPA, ASHRAE, IEC and WHO
practice.

The UI is **Arabic by default with a full English version** (toggle in the
header; pages switch to left-to-right). Lists and checklist items have
optional English names.

## What it does

* **Work orders** with المنظومة, مجموعة الأصل, asset, contractor, priority and a
  report date; the due date defaults from the priority's resolution target.
* **Inspections** on the phone, one item per card, with photos (shrunk on the
  phone to 1600 px before upload, location and time stamped, drawing on a copy), signatures, and **offline** use: saves made
  without a connection are kept on the phone and sent when it returns. The app
  is installable (PWA).
* **Findings** with corrective action, root cause, owner, evidence photos and
  repeat detection. The contractor fixes them through Maximo; the inspector
  checks the fix, attaches the photo and closes the finding.
* **Safety reports** (optional, no-blame): **near miss** (حادث وشيك (Near Miss)) and
  **lost-time accident** (حادث مهدر للوقت (LTA): work time lost, with or
  without an injury). Inspectors report them from `/incidents`, the review
  step of either inspection, or the work order page; a work order is not
  required. Witnesses with phone numbers and external reports (police, civil
  defence…) with their files can be added. The form is
  mostly taps and follows ISO 45001 §10.2, OSHA 1904 days-away counting and
  ESAW coding. Near misses get a 3×3 risk rating. Corrective actions become
  findings, and a report closes with a short note (days lost for an LTA);
  root-cause investigation stays with HSE. Reports never
  change scores. Counts and days since the
  last LTA appear on the dashboard, scorecard, print and Excel.
* **محضر إثبات حالة**: a signed A4 record of a serious violation, from a
  finding or a work order, with photos, witnesses, both signatures (the
  contractor's representative can add reservations or be recorded as
  refusing) and a verification QR. The representative can also add
  reservations when signing an inspection.
* **الفرضيات** (contractor response drills, its own section at `/drills`):
  unannounced tests of contractor readiness. Staff stage a fault (a broken pipe,
  a power cut), raise the report, and record the response by tapping
  «رفع البلاغ الآن», «وصل الفريق الآن» and «عادت الخدمة الآن» (or correct the
  times as hours:minutes). Each criterion shows «كيف أتحقق؟» guidance (from the
  SOPs, else global practice) and is marked «تم», «تم جزئياً» (half its
  weight, with a note), «لم يتم» (a standard reason and a photo) or «لا ينطبق».
  One tap records a no-show. Criteria are weighted and each scenario has its
  own pass mark (70% by default); changing them recalculates past drills.
  **Plans** carry a target number of runs («منفّذ 1 من 3») and import from the
  old 16-column drill sheet. **Service availability** (when power and water
  reach each site, and from whom) blocks starting or sending a drill that
  needs a service before it arrives. Contractors outside the system can be
  named, the metal tag can be scanned with the camera, and photos are filed
  before or after the repair. A dashboard (by system too), list, Excel export
  and A4 print. Practice followed: ISO 22301 §8.5 exercises and HSEEP
  evaluation guides, with response and repair times as in EN 15341.
* **Made for everyone**: a «الخطوة التالية» banner on each work order, quick
  views above lists, folded filters and card lists on phones, large tap
  targets, confirmations before destructive taps, plain wording, and a
  role-aware **«كيف يعمل النظام؟»** guide (`/help`) that new users are
  pointed to once.
* **«مهامي»** and **assignments**: a supervisor assigns each sampled job to a
  named inspector; a failed after-work inspection books a re-inspection
  automatically. **In-app notifications** for assignments and due-soon and
  overdue findings.
* **Dashboard** with KPIs, criteria, monthly trend and insights; **contractor
  scorecards** with a weighted composite score and A4 reports; **change
  history** per work order and an admin audit log; search.
* **Electronic signatures**: the inspector signs every inspection; the
  contractor's representative signs on the inspector's phone on site, or is
  recorded as absent with the reason; quality management approves accepted
  work orders. Sign by drawing, typing the name or a saved signature. Each
  signature is sealed (see below) and carries a verification code and QR on
  the printed record.
* **Location**: each inspection records the inspector's GPS fix and shows it
  on a map. Sites are the four places (منى, عرفات, مزدلفة, حمى المشاعر) and
  carry no coordinates.
* **Asset register**, built automatically from work orders: each asset's
  history and repeat failures.
* **PDF records** per work order (singly or by filter), findings lists,
  monthly reports, Excel export and import.
* **Security**: optional two-step verification, admin-issued one-time reset
  links, Microsoft (OIDC) sign-in when configured.

Stack: **Go** · **templ** · **HTMX** · **Alpine.js** (CSP build) · **Tailwind v4** · **PostgreSQL 18** · Docker.

---

## Quick start

Only **Docker** (with Compose v2) and **just** are needed on the host. Go, Node
and Postgres are not. This works on Fedora Atomic / Bluefin, macOS and Linux.

```sh
cp .env.example .env      # first-run admin account lives here
just up                   # builds the dev image, starts Postgres + the app
```

Open <http://localhost:8080> and log in with `ADMIN_EMAIL` / `ADMIN_PASSWORD`
from `.env` (default `admin@kidana.local` / `change-me-now`). Change the
password from the user menu.

For something to look at, `just seed` fills the dev database with about 150
realistic dummy work orders, inspections and findings (`just seed -reset`
replaces them). Demo inspectors log in as `insp1@demo.kidana.local` …
`insp4@…`, and contractor users as `contractor1@demo.kidana.local` …
`contractor6@…`, all with the password `demo-password`. The seeder refuses to
run in production.

The app hot-reloads: editing `.go`, `.templ`, `.sql` or `.css` files rebuilds
and restarts it (air). Refresh the browser to see changes.

### Everyday commands

| Command | What it does |
|---|---|
| `just up` / `just down` | Start / stop the stack (data is kept) |
| `just logs` | Follow app logs |
| `just test` | Unit + integration tests (uses the `kidana_quality_test` database) |
| `just lint` | golangci-lint, after regenerating code |
| `just gen` | Regenerate templ components and sqlc queries |
| `just seed` | Fill the dev database with dummy data (`-reset` wipes it first) |
| `just migration add_thing` | New SQL migration in `internal/db/migrations` |
| `just psql` | psql into the dev database |
| `just shell` | Shell inside the dev container |
| `just ui-check` | Playwright walkthrough of the whole UI (phone + desktop, all roles), with screenshots in `tmp/ui-check/` |
| `just image` | Build the production image |
| `just nuke` | Delete the stack **and all its data** |

Prefer an IDE? `.devcontainer/devcontainer.json` opens the same container in
VS Code or JetBrains with Go, templ, Tailwind and htmx extensions.

## Roles

| Role | Can |
|---|---|
| مدير النظام (admin) | Everything, plus settings: checklists, sites, المنظومات, مجموعات الأصول, contractors, users; re-open submitted inspections |
| مدقق (inspector) | Create work orders, run during/after inspections, record and close findings, assign inspections, import/export |
| مقيّم فرضيات (drill_evaluator) | Seasonal: الفرضيات only. Runs the ones planned for them and starts new ones; sees only their own. Every other page returns 403 (deny-by-default guard) |
| مشاهد (viewer) | Read-only |

Any account can have an end date («نشط حتى»): from the next day it can't sign
in and its sessions end, so seasonal accounts switch themselves off.

Contractors have **no accounts**: they work in IBM Maximo. Results reach them
as the signed A4 work order record and the contractor scorecard report.

## Scoring

```
score = Σ(weight × factor) ÷ Σ(weight of applicable criteria) × 100
factor: مطابق 1 · مطابق جزئياً 0.5 · غير مطابق 0 · لا ينطبق excluded
```

An inspection **passes** at ≥ 80% **and** when no *critical* criterion (safety
during the work; the functional test and safe return to service after it) is
rated غير مطابق. Grades: ممتاز ≥ 90, جيد جداً ≥ 80, جيد ≥ 70,
مقبول ≥ 60, ضعيف below.

Checklist item weights are percentages and must total exactly 100.

The **contractor score** (التقييم العام) weighs five parts, admin-editable and
totalling 100 (defaults): after-work 35, during-work 15, resolution time 15,
findings closed on time 15, **الفرضيات 20**. The فرضيات part counts only with
at least 3 submitted فرضيات in the period; until then, like any unknown part,
it is left out and the others are scaled up.

Each stage has a **general checklist**, and admins can add **specific
checklists** for one or more المنظومات (e.g. the camps) and/or a مجموعة الأصل;
a new inspection uses the most specific one that matches. Checklists are
**versioned**: editing one creates a new version of that checklist, so old
inspections keep the criteria and weights they were scored with.

## Data in and out

* **Work order PDF**: every row in the work order list has a print action, the
  detail page has «طباعة», and «طباعة النتائج PDF» prints every work order
  matching the current filters (up to 300), one A4 record per page with page
  numbers: verdict, scores, details, both checklists, findings and a
  sign-off block. Save as PDF from the browser's print dialog.
* **Export**: Excel (summary with logo, inspections with every rating,
  findings, and the active checklists with the scoring rules), with the
  current dashboard filters, including pass/fail. There is also a
  print-optimised A4 report with charts and the open findings (save as PDF
  from the browser).
* **Import**: the work-order template, for loading a batch of the jobs picked
  for checking in Maximo. Its date columns are real dd/mm/yyyy date cells, validated like the drop-downs.

## Settings to confirm with the business

All are admin-editable; the seeded values are defaults:

* **Resolution targets** (Settings → زمن الحل والتقييم): emergency 1 day, high
  3, normal 7; critical findings 2 days, normal 7.
* **Scorecard weights**: after-work 40, during-work 20, resolution targets 20,
  findings closed on time 20.
* **Root cause categories** for findings (in code: `domain.RootCauseLabels`).

## Production

```sh
cp .env.example .env.prod   # set POSTGRES_PASSWORD, ADMIN_*, SIGNING_KEY, SESSION_SECURE=true
just prod
```

* Runs as a non-root distroless image. Migrations run automatically on start.
* Microsoft sign-in: set `OIDC_ISSUER`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`
  and `OIDC_REDIRECT_URL` (see `.env.example`). Users must already exist with
  the same email.
* There is no email: notifications are in-app, and password resets are links
  an admin creates and hands over.
* The app listens on 127.0.0.1:8083 behind the shared Caddy (see Deploy). Set `TRUST_PROXY=true`.
* The `backup` service writes a nightly `pg_dump` to `./backups` and keeps 14
  days. Copy these off the server. Photos live in the `uploads` volume, so back
  that up too.

## Deploy

The three Kidana apps (mashaer-analytics, Tetra, kidana-qa) share one server.
Each publishes only on localhost; one Caddy, installed on the host
(`sudo dnf install caddy` or `sudo apt install caddy`), serves them on their own
subdomain with automatic HTTPS. Point an `A` record for each subdomain at the
server, then put this in `/etc/caddy/Caddyfile` and run `sudo systemctl reload caddy`:

```caddy
(app) {
	encode zstd gzip
	header {
		Strict-Transport-Security "max-age=31536000; includeSubDomains"
		X-Content-Type-Options nosniff
		X-Frame-Options DENY
		Referrer-Policy strict-origin-when-cross-origin
		-Server
	}
}
mashaer.example.com { import app; reverse_proxy 127.0.0.1:8081 }
tetra.example.com   { import app; reverse_proxy 127.0.0.1:8082 { flush_interval -1 } }
qa.example.com      { import app; reverse_proxy 127.0.0.1:8083 }
```

Replace `example.com` with your domain. Start each app with `just prod` in its repo.

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for how the code is organised.

## Electronic signatures

Built to the Saudi **Electronic Transactions Law** (M/18, 1428H) and the
common baseline for simple electronic signatures (ESIGN/UETA, eIDAS SES):

* **Intent and consent**: the signer ticks a statement shown in their
  language; its text and version are stored with the signature.
* **Attribution**: inspectors and admins sign as their own account; the
  contractor's representative signing on the inspector's device types their name.
* **Integrity**: each signature stores an envelope (a snapshot of what was
  signed, signer, time, IP, device, GPS, and the SHA-256 of the image). Its
  SHA-256 is sealed with an HMAC using `SIGNING_KEY`, so neither the record nor
  the evidence can be changed, even in the database, without it showing.
* **Verification**: `/verify/<code>` (the code and QR are on the print)
  re-checks the seal and image and compares the record now with what was
  signed: valid, changed after signing (with what changed), withdrawn, or invalid.
* **Lifecycle**: reopening an inspection withdraws its signatures; the quality
  approval is withdrawn when the work order stops being accepted. Withdrawn
  signatures are kept, and signed work orders can't be deleted.

Keep `SIGNING_KEY` secret and stable. To rotate it, put the old key in
`SIGNING_KEYS_OLD`. Certificate-based (PKI) signatures need a licensed
certification authority (NCDC in Saudi Arabia) and are not part of this app.

## Map tiles

Maps use the public OpenStreetMap tiles (attribution shown on every map). They
suit light internal use. For heavy use, point Leaflet at your own or a
commercial tile server (`osmTiles` in `web/static/js/app.js` and the CSP
`img-src` in `internal/web/middleware.go`). Site coordinates can always be
typed when the map can't load.

## Dates

Gregorian dates are shown as **dd/mm/yyyy**, with the **Hijri (Umm al-Qura)** date
alongside, read-only, on screens, in the print report and in Excel exports.
Date inputs keep the native picker, and a dd/mm/yyyy + Hijri line under each one
confirms the chosen date whatever the browser's locale. Imports accept
dd/mm/yyyy, yyyy-mm-dd, Excel dates and Arabic-Indic digits.

## Notes

* The brand font (Avenir Next Arabic) is self-hosted from `web/static/fonts`.
  Confirm Kidana's font licence covers web embedding before going live.
