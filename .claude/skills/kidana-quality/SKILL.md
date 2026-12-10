---
name: kidana-quality
description: How to build in the Kidana Quality maintenance-quality app (Go + templ + HTMX + Alpine CSP + Tailwind v4 + Postgres, Arabic RTL, Kidana brand). Use for ANY work in this repo — new pages or screens, UI components, styling/theming, dashboard KPIs or charts, inspection/checklist/criteria changes, work-order or finding features, Excel import/export, migrations and queries, tests — and whenever someone asks what the app is, how its during/after inspection model works, how printing, translation, assignments or offline mode work, or how to make something "look like the rest of the app".
---

# Kidana Quality

A quality system for Kidana's maintenance contractors. Every **work order** (أمر عمل) or preventive maintenance job (صيانة وقائية) can be inspected twice:

- **فحص أثناء التنفيذ** (during the work, `during`): a Kidana inspector goes with the contractor *while* the work happens and checks *how* it is done (safety and permits, the approved procedure, materials, technician competence and calibrated instruments, protection of the site, arrival on time).
- **فحص بعد التنفيذ** (after the work, `after`): checks the *result* (functional test, safe return to service, readings, workmanship, cleanliness, documentation and CMMS closure).

**Never write "QA"/"QC"** anywhere (UI, code, docs): the business doesn't use those words. Short labels are «أثناء التنفيذ» / «بعد التنفيذ».

Each failed check becomes a **finding** (ملاحظة) with a corrective action, owner and due date. A work order is **accepted** (معتمد) automatically when its latest after-work inspection passes and no findings are open. Work orders carry a **المنظومة** and a **مجموعة الأصل** (independent admin-managed lists) and a priority of عادي / عالي / طارئ. Read `references/domain.md` before changing any rule, criterion or status. The app is used by people who are not comfortable with computers: follow "Made for non-technical users" in `references/design-system.md` (big taps, one next action, quick views, visible hints, confirmations, plain words).

## What the app does today (feature map)

| Area | Route(s) | Highlights |
|---|---|---|
| Dashboard | `/` | KPIs, criteria per stage, by site/grade/contractor, **monthly trend**, insights, «ما يحتاج انتباهك». Filters: stage, type, site, `system`, `group`, contractor, result, dates |
| Safety | `/incidents`, `/incidents/new`, `/incidents/{id}`, `/work-orders/{id}/incidents/new` | Optional near-miss / LTA (time lost, with or without injury) reports; no work order needed; witnesses (`PeopleRows`), external reports with files; risk matrix, close with a note (no investigation step: HSE owns that), corrective actions as findings; never affects scores |
| محاضر | `/records`, `/records/{id}`, `/records/{id}/print` | محضر إثبات حالة: a signed record of a serious violation from a finding or work order; witnesses, photos, inspector + rep signatures (reservations or a refusal with a reason), sealed and printed A4 with a verify QR |
| الفرضيات | `/drills`, `/drills/mine`, `/drills/list`, `/drills/new`, `/drills/{id}`, `/drill-scenarios`, `/drill-plans`, `/drill-utilities` (admin) | Contractor response drills, kept apart from inspections (sky accent, «فرضية» badge, own tab row): «رفع البلاغ» clock stamps and an hours:minutes time editor, one-tap no-show, weighted criteria with «كيف أتحقق؟» guidance and «تم / تم جزئياً / لم يتم / لا ينطبق», a pass mark per scenario (editing either recalculates past runs), plans with target runs and the 16-column sheet import, **service availability** (power/water by site and water point) that blocks runs needing a service before it arrives, outside contractors, tag QR scan (`qrScan`), before/after photos; dashboard (by system too), Excel, A4 print; 5th part of the contractor score from 3 runs. Library and plans live outside `/drills/…` because `/drills/scenarios/{id}` would clash with `/drills/{id}/…` in the mux |
| Help | `/help` | Plain-language, role-aware guide; new users get a one-time «جديد هنا؟» banner |
| My tasks | `/my/tasks` | Inspections the supervisor assigned to me (inspectors start here after login) |
| Work orders | `/work-orders`, `/work-orders/{id}` | Quick tabs, filters incl. priority and `sla` (breached/at risk); detail with «الخطوة التالية», facts, SLA pill, report date, timeline, **assignments card**, findings, **history**. Save-and-add, copy, admin delete |
| Work order print | `/work-orders/{id}/print`, `/work-orders/print?…` | A4 record: verdict, scores, details, checklists, findings, signatures; «تضمين الصور» adds photos |
| Inspections | `/inspections/{id}` | Phone stepper with autosave, the checklist's SOP box and «كيف أتحقق؟» under each criterion, photos (location/time; draw on a copy at `/attachments/{id}/annotate`), findings, signatures on review, location stamp; **works offline** (queue + service worker) |
| Findings | `/findings`, `/findings/{id}/edit` | Quick tabs, filters (severity, stage, system, group, contractor, repeats), Excel/PDF; the inspector closes with a note and photos; root cause, owner, evidence photos, repeat tag |
| Assets | `/assets`, `/assets/{id}` | Register built from work orders; history and repeat failures |
| Contractors | `/contractors`, `/contractors/{id}`, `/reports/contractor/{id}` | Ranking by composite score, scorecard with trend and weakest criteria, A4 report |
| Search | `/search` | Work orders, assets, findings; exact ref redirects. Header search box |
| Notifications | `/notifications` (+ bell) | In-app only; rendered in the reader's language |
| Data & reports | `/data`, `/reports/print`, `/reports/export.xlsx` | Print report, Excel export, import template, **monthly report runs** |
| Settings (admin) | `/admin/...` | Checklists (optionally scoped to a system/asset group; each SOP asset group has its own pair from migration 00036; SOP note and per-criterion guidance), the four sites (no pins), systems, asset groups (also added in bulk from an Excel list), contractors, users (staff only, reset links, 2FA reset), SLA targets and scorecard weights, audit log |
| Account | `/account/security`, `/forgot`, `/reset/{token}`, `/login/2fa`, `/auth/oidc` | Optional TOTP 2FA, admin-issued reset links, OIDC sign-in |

Dev data: `just seed` (or `just seed -reset`) loads ~150 realistic work orders (all four types, some Maximo numbers) inspected with the list the app would pick, findings, assignments, safety reports with witnesses and external reports, محاضر, notifications, ~45 فرضيات with plans, partial results and outside contractors, and service availability (mist water not yet available, so mist scenarios show as waiting) (inspector login `insp1@demo.kidana.local`, seasonal drill evaluator `frd1@demo.kidana.local`); never in production.

Everything shows dates as dd/mm/yyyy with the Umm al-Qura Hijri date alongside.

## The look in one paragraph

Clean, quiet, data-first ("Style 1": shadcn/Linear-like minimalism) with Kidana's palette. That means white cards with hairline `ink-10` borders on an `ink-5` page, charcoal text, **gold for the primary call to action and accents**, olive green for pass, and muted brick (`fail`) for fail. The app is RTL Arabic set in Avenir Next Arabic, with tabular LTR-isolated numbers. Phone screens use the **field pattern**: one criterion per card, large 48px+ tap targets, a sticky live score. The dashboard uses a **bento** grid. Brand rule: **only lighter tints of the brand colours, never darker shades.** Full system: `references/design-system.md`.

## Before you start

1. **The host has no Go or Node.** Everything runs through Docker via `just` (`just up`, `just gen`, `just test`, `just lint`). See `references/stack.md` for the dev environment and its gotchas.
2. Find the closest existing screen or component and copy its patterns. Inventing a new one is the last resort. Catalogue: `references/components.md`.
3. For any change that touches data, follow the order in `references/recipes.md`: migration → query → `just gen` → domain rule + test → handler → view → test.

## Non-negotiables

- **Business rules live in `internal/domain`** as pure functions with table-driven tests. Handlers stay thin.
- **SQL lives in `internal/db/queries/*.sql`** and goes through sqlc. Schema changes always get a new goose migration; never edit one that has been applied.
- **Alpine is the CSP build.** Register components with `Alpine.data()` in `web/static/js/app.js`. Templates reference properties or methods only, with no inline JS. Don't use `hx-on`, because htmx eval is disabled.
- **Arabic UI copy**, written in the user's language: short, direct, active ("حفظ", "إرسال الفحص", "تم إغلاق الملاحظة"). Enum labels go in `internal/domain/labels.go` and nowhere else.
- **Every UI string is translatable.** Wrap it: `t(ctx, "…")` / `tf(ctx, "…%s", x)` in templates, `appctx.T`/`Tf` in handlers, `i18n.T(l, …)` in Excel/domain. Add the English to `internal/i18n/catalog_en.go` (`TestCatalogComplete` fails otherwise). Names with an English column render with `nm(ctx, ar, en)`. Use logical CSS (`ms/me/ps/pe/start/end`) and `backArrow(ctx)` so English (LTR) works.
- **No contractor accounts, portal, in-app sampling or public API**, by decision: the team checks about 1% of jobs picked in IBM Maximo, and contractors work in Maximo. See `references/domain.md` before adding any of them back.
- **Notify, don't email.** Use `s.notify(ctx, q, users, note{kind, link, dedupe, params})`; add the message template for a new kind in `views.NotificationText`.
- **Use Kidana tokens only** (`ink`, `gold`, `green`, `sky`, plus `fail` for semantics). No raw hex values in templates except where SVG needs a literal colour.
- **Dates**: display Gregorian as **dd/mm/yyyy** with the **Umm al-Qura Hijri** date alongside (read-only). Use `@DateText`, `@DateInline` and `@HijriText` in views and `internal/dates` in Go. Store and submit ISO only.
- **Numbers inside Arabic text**: put percentages through `domain.Pct` / `domain.PctVal` (bidi-isolated, so you never get "%50"), and counted nouns through `count(ctx, n, domain.NounX)` (views) or `domain.CountIn(lang, …)` for correct agreement in both languages (فحصان، 5 فحوصات، 12 فحصاً / 5 inspections).
- **Forms validate on the server.** On error, re-render with status `422` and `Errors map[string]string`, keeping what the user typed; a multi-part settings form saves all or nothing. Numbers go through `form.Int` / `domain.ASCIIDigits` so Arabic digits work; use `type="text" inputmode="numeric"` for them.
- **Built-in safety nets** (app.js): POST forms disable their button after one tap; forms with `data-guard` warn before leaving with unsaved typing; failed htmx saves show a toast; after a 422 the first error scrolls into view. Mark new edit forms with `data-guard`.
- **Every mutation** runs in `db.InTx` when it touches more than one row, calls `s.audit(...)`, and calls `s.refreshWorkOrderStatus(...)` if it can change acceptance.
- After editing `.templ` or `.sql`, run `just gen`. Generated files are committed.

## Reference map

| Need | Read |
|---|---|
| What the during/after stages, findings, acceptance and verdict mean, scoring, criteria, lookups, roles, glossary | `references/domain.md` |
| Colours, type, spacing, layout patterns, RTL, copy tone, do/don't | `references/design-system.md` |
| Existing templ components and CSS classes, with usage | `references/components.md` |
| Step-by-step: new page, new field, new criterion/stage, KPI/chart, htmx partial, Alpine component, Excel column, tests | `references/recipes.md` |
| Docker/just dev loop, project layout, security model, gotchas | `references/stack.md` |

## Definition of done

- `just gen` leaves no diff, and `just test` and `just lint` pass.
- `just ui-check` (Playwright walkthrough, both widths, all roles) reports no failed steps and no console errors. Look at the screenshots in `tmp/ui-check/` for anything you touched.
- The screen works in **Arabic and English** (`lang` cookie `en`), and the catalog test passes.
- The screen works at **390px phone** and **desktop** widths, with no horizontal page scroll (only tables scroll, inside `overflow-x-auto`; the A4 print preview scrolls inside `.sheets`).
- Empty states, validation errors and the viewer role (read-only) are all handled.
- Text is Arabic and RTL-correct, and numbers use `.num`.
