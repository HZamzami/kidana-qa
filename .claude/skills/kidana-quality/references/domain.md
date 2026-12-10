# Domain: what the app models and why

## The problem

Kidana (شركة كدانة للتنمية والتطوير) runs maintenance at the holy sites (منى، عرفات، مزدلفة، مكة) through contractors. Its Operations Quality department (إدارة جودة العمليات, قطاع العمليات) must prove that the work is done **safely and correctly**. The earlier tool scored each job once against one mixed checklist and kept data only in the browser. This app splits the two questions the business really asks:

| | During the work — فحص أثناء التنفيذ | After the work — فحص بعد التنفيذ |
|---|---|---|
| Code / enum | `during` (`domain.StageDuring`) | `after` (`domain.StageAfter`) |
| When | During the work, inspector on site with the contractor | After the work is finished |
| Question | Is the contractor working the right way? | Is the result right and safe? |
| Practice it follows | In-process inspection (ISO 9001 §8.5.1 controlled conditions; ISO 45001 safe systems of work) | Post-maintenance inspection and testing before release (ISO 9001 §8.6; EN 13306) |
| Typical frequency | Sampled; may happen several times on long jobs | Expected for every job; repeats after a failure |
| Seed checklist | D1 safety & permits (30, **critical**), D2 approved procedure & checklist (20), D3 approved materials (15), D4 technician competence & calibrated instruments (15), D5 protection of site, nearby assets & environment (10), D6 arrival/response time (10) | A1 functional test after maintenance (30, **critical**), A2 safe return to service — locks off, guards back (15, **critical**), A3 checklist & readings (15), A4 workmanship (15), A5 site cleanliness (10), A6 documentation & WO closed in CMMS (15) |

**Never call them QA/QC** in UI, code or docs: the business doesn't. Full names: «فحص أثناء التنفيذ» / «فحص بعد التنفيذ»; short (pills, columns): «أثناء التنفيذ» / «بعد التنفيذ» (`Stage.Label()` / `Stage.Short()`).

Each stage's weights sum to 100. Admins can change them, and every change creates a new checklist **version**.

**Per-asset lists (migration 00036).** The table above is the general pair. Each asset group from the Mina SOPs has its own pair, picked first for its work orders (asset group → system → general): during = D1 safety (25, critical, with the asset's isolation rules), D2–D4 the SOP's PM/OP steps (12/12/11), D5 materials, D6 competence, D7 site, D8 response (10 each); after = A1 functional test against the SOP's **section 14 acceptance values** (25, critical, values listed in its guidance), A2 safe return (15, critical), A3–A5 specific checks (10 each), A6 workmanship, A7 cleanliness, A8 Maximo documentation from section 13 (10 each). SOP map: boards ELEC-001–004, SCADA ELEC-005, fire alarm ELEC-006, sprinklers FIRE-001 + MECH-002 (valve rooms), lifts/escalators MECH-008/009, split AC HVAC-001/002, doors MECH-007, tents CIVL-002, fences CIVL-001, retaining walls CIVL-003, kerosene MECH-001 + FIRE-002, stoves MECH-003/004, exhaust fans MECH-005, cold rooms MECH-006. Chillers, AHUs, generators, pumps, water tanks, lighting and CCTV have no SOP and follow NFPA/ASHRAE/IEC/WHO practice (their SOP note says so). Every criterion's `guidance` ends with «المرجع: …». The same SOPs feed the drill criteria guidance (00033). Timeliness is deliberately **not** an after-work criterion: on-time rate is measured from `planned_date`/`actual_date`, so scoring it too would count it twice.

## Entities

```
work_orders 1──* inspections 1──* inspection_items
            1──* findings
inspections 1──* attachments (photos)
work_orders 1──* signatures · inspections 1──* signature_requests
checklist_templates 1──* template_criteria
```

- **work_order**: the CMMS job. `ref` is unique (case-insensitive) and `type` is `PM` (صيانة وقائية), `CM` (صيانة تصحيحية, renamed from `WO`), `EM` (صيانة طارئة) or `PdM` (صيانة تنبؤية), with an optional `maximo_ref` (not unique, searchable). It also holds site, **system** (`systems`, shown as **المنظومة**: the facility or programme, e.g. منشأة الجمرات), **asset group** (`asset_groups`, shown as **مجموعة الأصل**: the kind of equipment, e.g. المبردات), asset, contractor, technician, **priority** (`normal`|`high`|`emergency` → عادي/عالي/طارئ, required, default `normal`), `planned_date` (PM schedule date or WO SLA due date), `actual_date` and `status`.
- **lookups**: `sites`, `systems`, `asset_groups` and `contractors` are independent admin-managed lists (Settings), each with `active` and `sort`. Excel import creates names it doesn't know. Systems and asset groups are deliberately not nested, so admins can organise both freely.
- **inspection**: `stage` (`during`|`after`) and `attempt` (1, 2, …; unique per WO and stage). It points to the exact `template_id` version it used and has a `status` of `draft` or `submitted`. `score`, `passed` and `critical_failed` are set on submit, and at most one draft per stage per WO is allowed.
- **inspection_item**: one row per criterion of the template, holding a `rating` (`C`/`P`/`N`/`NA`, or null for unrated) and a `note`.
- **finding** (NCR): `description`, `corrective_action`, `owner`, `due_date`, `severity` (`normal`|`critical`) and `status` (`open` → `in_progress` → `closed`, with a `closure_note`). It can link to an inspection and a criterion.
- **checklist_template**: a family of versions (`family_id`, `version` within it, one `active` per family), scoped by asset group and/or systems (none = general), with `sop`/`sop_en` shown at the top of the inspection. Criteria carry `guidance`/`guidance_en` («كيف أتحقق؟»).
- **attachment**: a photo on an inspection, optionally tied to a criterion, stored through `storage.Store`.
- **audit_log**: who did what, and when, for every mutation.

## Rules (all in `internal/domain`)

**Scoring** (`domain.Evaluate`), the formula Kidana already uses:
```
score  = Σ(weight × factor) ÷ Σ(weight of rated, applicable criteria) × 100   (1 decimal)
factor = C 1 · P 0.5 · N 0 · NA → excluded from numerator and denominator
passed = score ≥ 80 AND no critical criterion rated N
```
Grades (`domain.Grades`): ممتاز ≥ 90, جيد جداً ≥ 80, جيد ≥ 70, مقبول ≥ 60, ضعيف below.

**Submit validation** (`domain.ValidateSubmit`):
- every criterion must be rated;
- they cannot all be "لا ينطبق";
- a failed result needs at least one finding on that inspection.

**Acceptance** (`domain.NextWOStatus`, applied by `web.refreshWorkOrderStatus`):
- `cancelled` is sticky;
- the latest submitted after-work inspection passed and there are 0 open findings → `accepted` (shown as **معتمد**);
- `accepted` but the rule no longer holds → `completed`;
- `open` with any submitted inspection → `in_progress`;
- otherwise the status stays as it is. Users may set open, in_progress, completed or cancelled by hand, never `accepted`.

**Electronic signatures** (`domain/esign.go`, `web/esign*.go`):
- Submitting an inspection requires the **inspector's signature** (draw, typed name or saved signature; uploading an image was removed) and ticking the consent statement (`domain.ConsentText`, versioned by `ConsentVersion`). The contractor's representative either signs now on the inspector's device (types their name) or is recorded absent with a reason (`domain.ValidateRepChoice`). There is no remote signing: contractors have no accounts.
- Admins sign the **quality approval** (اعتماد إدارة الجودة) of an `accepted` work order. It seals the after-work inspector signature's hash.
- Each signature stores an envelope (snapshot + signer, time, IP, device, GPS, image SHA-256). Content hash = SHA-256 of its canonical JSON; seal = HMAC-SHA256 with `SIGNING_KEY`; verify code (XXXX-XXXX-XXXX) from the seal. `/verify/{code}` reports valid · changed after signing (lists what) · withdrawn · invalid · legacy.
- Reopening an inspection withdraws its signatures; leaving `accepted` withdraws the approval (`refreshWorkOrderStatus`). Signatures are never deleted, and a work order with signatures can't be deleted.
- Legal basis: Saudi Electronic Transactions Law (simple e-signature with intent, attribution, integrity, audit trail). PKI/certificate signatures are out of scope.

**Location** (`domain/geo.go`): nothing typed carries coordinates. Each inspection (and photo, and signature) records the inspector's GPS fix, shown on a map with Google Maps/OSM links. **Sites** are a fixed list of four (migration 00022): منى (Mina), عرفات (Arafat), مزدلفة (Muzdalifah), حمى المشاعر (External); the work order Excel import matches a site by Arabic or English name and skips rows with an unknown one instead of creating it. There is no pass/fail "on site" verdict (sites like منى are far bigger than any radius), and work orders and assets carry no pins (removed: typing coordinates was a burden nobody needed).

**Verdict** (`domain.WOVerdict`), shown on the printed record: ملغى (cancelled) · معتمد (accepted) · غير مطابق — بانتظار إعادة الفحص (latest after-work failed) · مطابق — بانتظار إغلاق الملاحظات (passed, findings open) · بانتظار الفحص بعد التنفيذ (not inspected after yet).

**Delay** (`domain.DelayDays`): `actual_date − planned_date` in days, where positive means late. On-time rate is counted per work order.

**Dashboard insights** (`domain.Insights`): observations and recommendations, including during-vs-after gap insights and critical-safety alerts. Risk thresholds: weakest criterion < 85%, sites or contractors below 80%, overdue findings, repeat failures on the same asset (≥ 2, which suggests a root-cause analysis), on-time rate < 90%, and a during−after gap ≥ 10 points.

**Report scope**: the dashboard, print report and Excel export share one set of filters (stage, type, site, system, asset group, contractor, result, date range; query keys `system` and `group`). Inspection-level filters apply to scores and charts. Finding counts and the open-findings table follow the work-order filters (site, system, asset group, contractor, type) and always show findings that are open *now*.

## Roles

| Role (`user_role`) | Label | Can |
|---|---|---|
| admin | مدير النظام | everything + settings + re-open submitted inspections |
| inspector | مدقق | create/edit work orders, run inspections, record and close findings, import/export |
| drill_evaluator | مقيّم فرضيات | seasonal; الفرضيات only (own ones). `drillsOnlyGuard` (middleware.go) is deny-by-default: add a path to `drillsOnlyAllowed` only if they must reach it |
| viewer | مشاهد | read only |
| contractor | مقاول | **no longer used.** Old accounts were deactivated (migration 00016) and stay only to name people in history. Admins can't create them (`domain.RoleOrder`). |

**Deleting**: only admins can delete a work order, and only before any inspection is submitted (a mistaken entry). After that it is a quality record: set it to `cancelled` instead. Draft inspections and findings can be deleted by editors; findings on submitted inspections must be closed, not deleted. There is no "clear all".

Check roles in the UI with `appctx.CanEdit(ctx)` / `appctx.IsAdmin(ctx)`, and enforce them on routes with `s.requireRole(...)` and the `edit` / `admin` guards (see `web/server.go`).

**Why there are no contractor accounts** (a decision, not an omission): the team checks about 1 in 100 work orders, picked in IBM Maximo. Contractors work in Maximo and won't keep up with a second app for a handful of findings a month. Results reach them as the signed A4 record (with its verification code) and the scorecard report. Don't bring back a portal, remote signing, in-app sampling or a public API unless the business asks.

## Glossary (use these exact Arabic terms)

| English | Arabic |
|---|---|
| work order | أمر عمل |
| preventive maintenance | صيانة وقائية |
| during-work inspection | فحص أثناء التنفيذ (short: أثناء التنفيذ). Not "رقابة", not QA |
| after-work inspection | فحص بعد التنفيذ (short: بعد التنفيذ). Not QC |
| system (facility / programme) | المنظومة (plural المنظومات) |
| asset group | مجموعة الأصل (plural مجموعات الأصول). Replaces the old "النظام" |
| priority: normal / high / emergency | الأولوية: عادي / عالي / طارئ |
| inspection | فحص |
| criterion / item | بند / معيار |
| compliant / partial / non-compliant / N/A | مطابق / مطابق جزئياً (جزئي) / غير مطابق / لا ينطبق |
| finding | ملاحظة |
| corrective action | الإجراء التصحيحي |
| owner (remediation) | مسؤول المعالجة |
| target close date | تاريخ الإغلاق المستهدف |
| critical | حرج / حرجة |
| accepted (work-order status) | معتمد. Not "مقبول", which is the 60–69 grade band |
| attempt | محاولة |
| inspector | المدقق |
| contractor / technician | المقاول / الفني |
| site / detailed location | الموقع / الموقع التفصيلي |
| asset | الأصل / المعدة |
| checklist | قائمة الفحص |
| score / grade | النتيجة / التقدير |

## Open business questions (don't decide them silently)

- Whether the during and after scores should be combined into one work-order score, and with what weighting. Today they are shown separately on purpose.
- Whether the during-work inspection becomes mandatory for certain priorities (e.g. طارئ) or systems.
- The seeded defaults for resolution targets, scorecard weights and root-cause categories (all admin-editable except the categories).

## Workflows added on top of inspections

**Finding workflow** (`domain.FindingAllowed`): open → in_progress → **closed by the inspector** with a note and optional photos (the contractor fixes it through Maximo; the inspector checks and attaches the evidence) → reopen. `responded` exists only on old records and is treated as open. A finding on the same asset and criterion within `domain.RepeatWindowDays` (90) gets `repeat_of` («متكررة»). The target close date defaults from `sla_targets` (`finding_<severity>`).

**Assignments** (`inspection_assignments`): one open assignment per work order and stage, always to a **named inspector** (the supervisor assigns). Reasons: manual, reinspection (booked automatically for the same inspector when an after-work inspection fails). Submitting that stage marks it done. Old rows may carry reason `sampling` (shown as «اختيار تلقائي»); in-app sampling and the open pool were removed (migration 00017) because the work orders are picked in Maximo.

**Resolution targets** (`sla_targets`, `domain.SLAState`): a WO's due date (`planned_date`) defaults to `reported_on` + days for its priority. States: met, breached, at_risk (due today/tomorrow), on_track.

**Scorecards** (`domain.Composite`, `domain.Rank`): composite of after-work average, during-work average, SLA met rate, findings closed on time and the فرضيات average (from 3 runs), with admin weights (`settings.scorecard_weights`); unknown parts are left out and the rest reweighted.

**Checklists and versions**: a checklist is a family (`checklist_templates.family_id`) of versions numbered 1, 2, … within it. «تعديل البنود» makes a new version of the same checklist (scope fixed); «قائمة فحص جديدة» starts a new family with its own scope: an asset group and/or several systems (`checklist_template_systems`, e.g. the three camp systems). `PickActiveTemplate` uses the most specific active one (asset group, then systems, fewer systems first, then general). Two active checklists of a stage may not overlap (`domain.ScopesOverlap`); the general one can't be stopped, specific ones can. **Weights always total exactly 100** (`domain.WeightGap`), for checklist items and for scorecard weights; forms show a live total and the server refuses anything else.

**Notifications** (in-app only): kinds `finding_due_soon`, `finding_overdue` (to the finding's creator), `assigned`, `reinspection`, `incident_reported`, `reset_request`. Old kinds from the removed portal still render for history. Stored with parameters and rendered per reader's language (`views.NotificationText`).

**Safety incidents** (`domain/incidents.go`, migration 00014): optional, no-blame reports on a work order, `near_miss` (حادث وشيك (Near Miss): nobody hurt, could have been) or `lta` (حادث مهدر للوقت (LTA): hurt and off work ≥ 1 shift). They are reported from the review step of either inspection (`stage` set, the inspection must belong to the WO) or from the work order page (no stage). Inspectors and admins file reports; viewers read them. The form follows ISO 45001 §10.2, OSHA 1904.7 (days lost capped at 180) and ESAW coding. Required fields: kind, time, event type, description, work stopped; for a near miss, worst likely outcome × likelihood → `IncidentRisk` (3×3: ≥6 high, ≥3 medium); for an LTA, person, employer, injury, body part and treatment (days lost may come later). Status `open → closed` (reopen allowed; the old `investigating` enum value is unused): closing needs a short note, plus days lost for an LTA. There is no root-cause step by decision: LTA investigation belongs to HSE's own system (migration 00021). A corrective action is a finding with `incident_id` (critical for an LTA or a high-risk near miss), so it blocks acceptance like any finding. **Reports never change scores, acceptance or signatures** (a client decision). Dashboard/scorecard/print/Excel show LTA and near-miss counts, days lost and days since the last LTA (`SafetySummary`); there is no LTIFR because there are no man-hours yet.

**الفرضيات** (`domain/drills.go`, `drill_weights.go`, `drill_plans.go`, `utilities.go`, `drill_stats.go`; migrations 00023–00025, 00031–00035): unannounced contractor response drills, separate from work orders and inspections. A scenario (fault type) has ordered criteria with expected result, «كيف أتحقق؟» guidance (from the SOPs, else global practice) and a **weight** (sum 100 ± 0.05, `ValidateScenarioCriteria`), plus its own `pass_mark` (default 70). A run copies the criteria into `drill_results` (with `criterion_id`); labels and guidance show the current text, and a criterion used in runs is retired (`active=false`, weight 0), never deleted. Saving a scenario recalculates every submitted run (`recalcScenarioDrills`). Results: pass / partial «تم جزئياً» (half the weight, needs a note) / fail (a reason from `DrillReasonOrder`, a note for «أخرى», and a photo) / na (left out). `DrillScoreWeighted`; passes at `DrillPassedAt(score, pass_mark)`. The `external` value is retired (migrated to na). Times: «رفع البلاغ» clock stamps (device time via `now_ms`, so offline taps keep their moment) or the hours:minutes editor (`drillTimeEditor`); evaluators can reopen their own run within 24 h (`CanReopenDrill`). A no-show (only after the report time is recorded) fails every criterion with reason `no_show`, exempt from the photo rule; failure analysis leaves no-shows out. **Plans** (`drill_plans`, `/drill-plans`) carry `target_runs` and import from the old 16-column sheet (`excel.ParseDrillPlans`, which also fills empty scenario texts and adds missing criteria with guidance via `MatchStep`). **Service availability** (`utility_availability`, `/drill-utilities`): scenarios declare `needs_power`/`needs_water`/`water_point`; `UtilityBlocks` picks the most specific row (site + point > site > point > all) and blocks starting or sending a run before `available_from` (planning earlier only warns; an empty date warns); `ServicesOn` pre-fills «الخدمات المتوفرة». Outside contractors go in `contractor_other`: in drill indicators, never in a scorecard. Planned runs notify the evaluator (`drill_planned`). The contractor score's 5th part is `DrillPart` (average score from `MinDrillsForScore` = 3 runs, else -1). Seasonal evaluators (`drill_evaluator`) see only their own; `users.active_until` ends any account (`domain.AccountActive`).

**Next step** (`domain.NextStep`): the work order page's «الخطوة التالية» banner, giving one sentence and one gold action (continue a draft, start after-work, verify a response, approve) and a 4-stage progress line.

**Glossary additions**: المنظومة (system), مجموعة الأصل (asset group), متكررة (repeat), مهامي (my tasks), «القائمة العامة» = the general checklist only, حادث وشيك (near miss), حادث مهدر للوقت (LTA), بلاغ (report), تعليق (a plain note — «ملاحظة» means only a finding), موعد الاستحقاق (due date; not "SLA"), التقييم العام (overall/composite score), مدة المعالجة (resolution time), فرضية / الفرضيات (contractor response drill), مقيّم فرضيات (drill evaluator), رفع البلاغ (raising the report), تم جزئياً (partly done), توفر الخدمات (service availability), محضر إثبات حالة (formal violation record), تحفظات (reservations), كيف أتحقق؟ (how to check: criterion guidance), زمن الاستجابة (response time), إعادة فحص (re-inspection), زمن الحل (resolution time), التقييم المركب (composite score), السبب الجذري (root cause).
