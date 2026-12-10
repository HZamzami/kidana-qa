# Recipes

Each recipe follows the same spine: **schema → query → `just gen` → domain rule + test → handler → view → test**. Skip the steps that don't apply.

---

## 1. Add a new page (read-only list or detail)

1. **Query** in `internal/db/queries/<area>.sql`:
   ```sql
   -- name: ListThings :many
   SELECT t.*, s.name AS site_name FROM things t JOIN sites s ON s.id = t.site_id
   WHERE (sqlc.narg(site_id)::bigint IS NULL OR t.site_id = sqlc.narg(site_id))
   ORDER BY t.created_at DESC LIMIT 500;
   ```
   Optional filters use `sqlc.narg(x)::type IS NULL OR …`. For joined nullable text, use `COALESCE(x, '')::text` so Go gets a `string`.
2. Run `just gen`.
3. **View** at `internal/views/things.templ`: a data struct, then `@App(...)` → `@PageHeader` → filter bar → `#things-results` card with table or `EmptyState`. Copy `findings.templ` (FindingsPage) as the template.
4. **Handler** in `internal/web/thing_handlers.go`:
   ```go
   func (s *Server) thingsList(w http.ResponseWriter, r *http.Request) {
       rows, err := s.q.ListThings(r.Context(), queryID(r, "site"))
       if err != nil { s.serverError(w, r, err); return }
       s.render(w, r, http.StatusOK, views.ThingsPage(views.ThingsData{Rows: rows, Query: r.URL.Query()}))
   }
   ```
   Return the full page every time; htmx's `hx-select` picks out the results fragment.
5. **Route** in `web/server.go` `routes()`: `mux.HandleFunc("GET /things", s.thingsList)`. Wrap it with `edit(...)` or `admin(...)` for restricted pages.
6. **Nav** (optional): add `{"/things", "الاسم", false}` to `nav` in `layout.templ`.
7. **Test**: add the path to the "Pages render" loop in `web_test.go`.

## 2. Add a field to work orders (full vertical slice)

Example: `building_no`.
1. Run `just migration add_building_no`, then write:
   ```sql
   -- +goose Up
   ALTER TABLE work_orders ADD COLUMN building_no text NOT NULL DEFAULT '';
   -- +goose Down
   ALTER TABLE work_orders DROP COLUMN building_no;
   ```
2. Add the column to `CreateWorkOrder` / `UpdateWorkOrder` in `queries/work_orders.sql` (and to `ListWorkOrders` if the table shows it). Run `just gen`.
3. In `web/workorder_handlers.go`, add it to `woInput`, `parseWO` (with `f.MaxLen`), and the create/update params. Prefill it in `workOrderEdit`.
4. In `views/workorders.templ`, add it to `WOFormValues`, the form (`@TextField`), and the detail `Fact`s.
5. Excel: add it to the template columns (`excel/template.go` `woColumns`), the parser (`parseWorkOrders` col map → `WorkOrderRow`), the import (`importWorkOrders`) and the export (`InspectionExport` + `inspectionsSheet`).
6. Tests: extend `TestTemplateRoundTrip` and the work-order part of `TestInspectionFlow`.

## 3. Change criteria or weights (no code)

Go to Admin → قوائم الفحص → "إصدار جديد من هذه". Edit or add rows, tick حرج for criteria whose failure must fail the whole inspection, then save with "تفعيل" ticked. Old inspections keep their version.

**Changing the seed** (only before the first deploy, or for a fresh install): edit `00002_seed.sql`. Weights per stage should sum to 100. Code prefixes are `D` for during and `A` for after; the Excel export orders columns by them (`excel.SortCriteria`). After changing the seed, reset with `just nuke && just up && just seed`. Keep `cmd/seed` in step with the checklists (its `findingText` keys are criterion **labels**, because the per-asset lists reuse the general labels under other codes; `listFor` picks each work order's list like the app). Tests that need the general lists use `e.plainGroup()`, an asset group with no list of its own.

## 4. Add a new business rule

1. Write a pure function in `internal/domain/*.go`. Don't import DB or HTTP packages there.
2. Add a table-driven test next to it (see `scoring_test.go`).
3. Call it from the handler or service. If it affects work-order status, change `NextWOStatus` and its test. `refreshWorkOrderStatus` already runs after every relevant mutation.
4. Messages shown to users are Arabic strings returned from the domain function (see `ValidateSubmit`).

## 5. Add a dashboard KPI or chart

1. Add the field to `domain.Summary` and compute it in `Summarize` (with a test in `analytics_test.go`). Add an insight in `Insights` if it deserves a recommendation.
2. KPI: add `@kpi(label, value, sub, tone)` in `dashKPIs`. Keep the row at 6 tiles, or change the grid columns to match.
3. Chart: add a `<section class="card p-4 …">` to the bento grid with an `h2 font-semibold mb-4`, then `@groupBars` or `@barRow`, or a new SVG component drawn on the same 0–100 scale. Pick a column span so the grid has no holes.
4. Mirror it in the print report (`data.templ` `ReportPrint`) and the Excel summary (`excel/export.go` `summarySheet`) so all three agree.

## 6. htmx partial update (autosave, inline add, swap)

- **Autosave** with no response body: `hx-post=... hx-trigger="change" hx-swap="none"`; the handler returns `204`. Send feedback with `toast(w, "…", "ok")`.
- **Re-render a fragment**: give the component a stable `id`, set `hx-target="#that-id" hx-swap="outerHTML"`, and have the handler render just that component (see `PhotoStrip`).
- **Validation errors inside a fragment**: render the fragment with `errs` and status `422`; `app.js` makes htmx swap it.
- **After a POST that changes the page**, use a normal form submit plus `http.Redirect(…, 303)` and `s.flash`. Use `redirect(w, r, url)` when the request may come from htmx (it sends `HX-Redirect`).
- **File uploads**: `hx-encoding="multipart/form-data"`, `http.MaxBytesReader`, `ParseMultipartForm`, then `s.store.Save` (sniffs the type and enforces the limit).
- **Never** use `hx-on` or inline `<script>`. CSP and `allowEval:false` block them.

## 7. Add an Alpine component (CSP build)

```js
// web/static/js/app.js, inside the alpine:init listener
Alpine.data("thingPicker", () => ({
  selected: null,
  init() { this.selected = this.$el.dataset.initial || null; },
  pick(ev) { this.selected = ev.currentTarget.dataset.value; },
  get hasSelection() { return this.selected !== null; },
}));
```
```templ
<div x-data="thingPicker" data-initial={ v }>
	<button type="button" data-value="a" x-on:click="pick">أ</button>
	<p x-show="hasSelection" x-cloak>…</p>
</div>
```
- Use `x-on:` and `x-bind:` (not `@` or `:`) so templ parses the attributes cleanly.
- Pass server data through `data-*` attributes (JSON for lists), never inline script.
- Keep expressions to property and getter names. Put logic in getters and methods.

## 8. Add an Excel export column or import format

- Export: `excel.Report(excel.ReportInput{...})` builds summary (with logo), inspections, findings and criteria sheets. Add the field to `excel.InspectionExport` (or `FindingExport`), append to `headers` and `vals` in the sheet builder, and fill it in `web/data_handlers.go` `exportExcel`. Write dates as `time.Time` with `st.date` (dd/mm/yyyy), never as text.
- Import: `excel.Parse` finds the header row by its titles in the first 10 rows. For a new import format, add a detector, a `parseX` function and a `KindX`, then handle the new kind in `web.importExcel`. Normalise text with `excel.Norm`, and parse values with `ParseDate`, `ParseRating`, `ParseType` and `ParsePriority`. Imports run in one transaction and report `Created`, `Skipped` and `Warnings` (with row numbers, in Arabic).

## 9. Tests

- **Domain/excel**: table-driven unit tests, no DB.
- **HTTP**: `internal/web/web_test.go`. `setup(t)` resets the test schema, migrates, and creates `admin@`, `inspector@` and `viewer@test.local` (password `test-password-123`). Use `e.login(email)`, then `e.post(c, path, url.Values{…})` / `e.get(c, path)`, and assert status codes and DB state through `e.q`.
- Run them with `just test` (all) or `just test -run TestInspectionFlow ./internal/web/`.

## 11. Add a filter to the dashboard, print report and export

These three share one scope (`reportScope` in `web/dashboard_handlers.go`), so one change covers all of them. The pass/fail `result` filter is the worked example.
1. Query: add `AND (sqlc.narg(x)::type IS NULL OR … = sqlc.narg(x))` to `ListSubmittedInspections` in `queries/reports.sql` (and to `FindingStats` / `ListOpenFindingsScoped` if it is a work-order attribute). Run `just gen`.
2. `views.DashFilters`: add the field; add an option list next to `ResultOptions` if it is a select.
3. `parseScope`: read the query param, validate it (reset unknown values to ""), and set the sqlc param.
4. `reportScope.query()`: include the key so print and export links carry it.
5. `describeScope` (`web/data_handlers.go`): add a human-readable part ("النتيجة: مطابق") for the report and export header.
6. Dashboard form: add `@FilterSelect(...)`.
7. Test: add `/?x=…` and `/reports/print?x=…` to the "Pages render" loop in `web_test.go`.

## 12. Add a guarded destructive action (delete, reset, …)

The admin work order delete is the pattern:
1. **Route** with the narrowest role: `mux.HandleFunc("POST /things/{id}/delete", admin(s.thingDelete))`. Use POST only, never GET.
2. **Server guard**: check the business rule in the handler, even if the UI hides the button. Refuse with `s.badRequest` and an Arabic message that names the alternative ("غيّر حالته إلى «ملغى»").
3. **Transaction**: `db.InTx`, rely on `ON DELETE CASCADE` for children, and call `s.audit(..., "deleted", details)`. Call `refreshWorkOrderStatus` if acceptance can change.
4. **Files**: list attachments *before* deleting rows, then remove them from `s.store` after the commit.
5. **UI**: show the control only when allowed, behind `x-data="confirmAction"` with a sentence saying exactly what will be lost, plus `btn-danger` and "تراجع". Never use `window.confirm`.
6. **Tests**: the wrong role gets 403, a blocked case gets 400, and the allowed case removes the row.

## 10. Visual check (no browser on the host)

`just ui-check` (stack must be running) runs `scripts/ui_check.py` in a Playwright container. It walks the whole system like a user: login and its failure, work order create/validate/duplicate/edit, the during-work phone flow with photo upload and a bad file, a critical fail with its finding, a refused submit, after-work attempts 1 and 2, the findings lifecycle, list filters, the dashboard, work order printing (single and filtered), the print report, the Excel template, the work order import (plus an unrecognised file), export, admin lookups/users/checklist validation, password errors, 404, and the viewer role.

- Screenshots go to `tmp/ui-check/NN-name.png` at **390px** (phone) and **1366px** (desktop) widths.
- At the end it prints **failed steps** and **console/network problems**. Both must say `none`; 4xx lines from deliberate error tests are filtered out.
- When you add a screen or flow, add a `@step` section to `scripts/ui_check.py`, then actually open the screenshots and check RTL, dates, numbers and empty space.
- It leaves `DEMO-*` / `IMP-*` records in the dev DB on purpose. Run `just nuke && just up` for a clean slate.

## 11. Add a lookup list (like المنظومة)

1. Migration: a table shaped like `sites` (`name` unique, `active`, `sort`) and a `work_orders.<x>_id` FK (NOT NULL if required) with an index.
2. Queries in `lookups.sql`: `List…`, `ListActive…`, `Get…ByName`, `Create…`, `Update…` (copy the `systems` block). Join it in `GetWorkOrder`, `ListWorkOrders`, `ListWorkOrdersForPrint` and `ListSubmittedInspections`, and add a `sqlc.narg` filter wherever the others filter.
3. Add it to `lookupSet` / `lookupOptions` (`web/options.go`), `lookupTitles` and the three switch statements in `admin_handlers.go`, and `adminNav`/`AdminHome`.
4. Form, list column or sub-line, filter (mind the even filter grid), detail fact, print fact, `woFilter`, `describeWOFilter`, `parseScope`/`describeScope` for reports.
5. Excel: template column + drop-down list, parser, `lookupResolver` (creates unknown names), export column, then shift the export's styled column indices.
6. Seeder (`cmd/seed`), tests (`web_test.go` posts, `TestTemplateRoundTrip`), `scripts/ui_check.py` form steps.

## 12. Print another record type

Copy the work order print: a `WithX…ForPrint` query sharing the list's filter function, batch-load children with `= ANY($1)`, assemble cards in the handler, render with `.sheet` pages and the `printPage` Alpine component. Add the row action, the detail button and a «طباعة النتائج» link inside the htmx results region, and a `ui_check` step. Verify by rendering a PDF with Playwright and reading it.

## 13. Add or change UI text (both languages)

1. Write the Arabic in the template wrapped: `{ t(ctx, "نص") }`, attributes `placeholder={ t(ctx, "…") }`, formats `tf(ctx, "عدد %d", n)`. In handlers use `appctx.T(ctx, …)` / `appctx.Tf`; in Excel/domain code take an `i18n.Lang` and use `i18n.T(l, …)`.
2. Run `just test ./internal/i18n/` — `TestCatalogComplete` lists strings without English. Add them to `internal/i18n/catalog_en.go` (keys are the exact Arabic, including leading/trailing spaces).
3. Check the page with the `lang=en` cookie (LTR) as well as Arabic.

## 14. Notify someone

Call `s.notify(ctx, q, userIDs, note{kind, link, dedupe, params})` inside the change's transaction. Add the kind's constant in `web/notify.go` and its sentence (with `tf`) in `views.NotificationText`; add both languages to the catalog. Use a dedupe key only for reminders that must not repeat.

## 15. A page contractors may see

Read `appctx.ContractorScope(ctx)` and pass it as the contractor filter of every list query; for one record, check `canSeeContractor(ctx, record.ContractorID)` and answer `s.notFound` otherwise. Pages they must not see use the `staff` guard.
