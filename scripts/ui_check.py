"""Full UI walkthrough (run with `just ui-check`).

Drives the running app like a user: every page at phone (390px) and desktop
(1366px) widths, all three roles, happy paths and error paths (validation,
403/404, login failure), photo upload, Excel template/import/export, print
report, findings lifecycle and admin settings. Screenshots go to
tmp/ui-check/<NN>-<name>.png; at the end it prints the failed steps and every
browser console error / failed request.

Uses the dev database and leaves DEMO-*/IMP-* records behind on purpose.
"""
import io
import os
import struct
import sys
import time
import traceback
import zlib

from playwright.sync_api import sync_playwright

BASE = os.environ.get("BASE_URL", "http://localhost:8080")
EMAIL = os.environ.get("ADMIN_EMAIL", "admin@kidana.local")
PASSWORD = os.environ.get("ADMIN_PASSWORD", "change-me-now")
OUT = sys.argv[1]
TAG = str(int(time.time()) % 100000)
REF = f"DEMO-{TAG}"

problems, failures = [], []
n = [0]


def shot(page, name, full=True):
    n[0] += 1
    page.screenshot(path=f"{OUT}/{n[0]:02d}-{name}.png", full_page=full)


def watch(page, tag):
    # 4xx "Failed to load resource" lines come from the deliberate error-path tests.
    # htmx logs its own error for the deliberately failed offline save; it is expected there.
    page.on("console", lambda m: m.type in ("error", "warning") and "Failed to load resource" not in m.text
            and not (tag == "offline" and m.text.startswith(("htmx:sendError", "htmx:afterRequest")))
            and problems.append(f"[{tag}] console {m.type}: {m.text}"))
    page.on("pageerror", lambda e: problems.append(f"[{tag}] pageerror: {e}"))
    page.on("response", lambda r: r.status >= 500 and problems.append(f"[{tag}] HTTP {r.status} {r.url}"))


def step(name):
    def deco(fn):
        def run(*a, **kw):
            try:
                return fn(*a, **kw)
            except Exception as e:  # keep going; report at the end
                failures.append(f"{name}: {e.__class__.__name__}: {str(e).splitlines()[0]}")
                traceback.print_exc(limit=1)
        return run
    return deco


def png_bytes(w=64, h=48, rgb=(181, 150, 102)):
    raw = b"".join(b"\x00" + bytes(rgb) * w for _ in range(h))
    def chunk(t, d):
        return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d) & 0xFFFFFFFF)
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b"")


def login(ctx, email, password, tag):
    page = ctx.new_page()
    watch(page, tag)
    page.goto(BASE + "/login")
    page.fill("#email", email)
    page.fill("#password", password)
    page.click("main button[type=submit]")
    page.wait_for_load_state("networkidle")
    return page


def visible_section(p):
    return p.locator("section[x-data=criterionCard]:visible")


def rate_flow(pp, ratings, finding_on=None):
    """ratings: labels for the first criteria (the rest are rated «مطابق»: the
    per-asset lists are longer than the general ones); finding_on: index to
    add a finding on."""
    total = pp.locator("section[x-data=criterionCard]").count()
    ratings = list(ratings) + ["مطابق"] * max(0, total - len(ratings))
    for i, label in enumerate(ratings):
        sec = visible_section(pp)
        sec.locator(f"label.rate:has(span:text-is('{label}'))").click()
        pp.wait_for_timeout(250)
        if finding_on == i:
            sec.locator("text=＋ تسجيل ملاحظة / عدم مطابقة").click()
            sec.locator("textarea[name=description]").fill("الفني فتح اللوحة دون تطبيق العزل والإقفال (LOTO)")
            sec.locator("textarea[name=corrective_action]").fill("إيقاف العمل فوراً وتطبيق LOTO وتوعية الفريق")
            sec.locator("input[name=owner]").fill("مشرف المقاول")
            sec.locator("input[name=due_date]").fill("2026-11-30")
            sec.locator("text=حفظ الملاحظة").click()
            pp.wait_for_timeout(600)
        btn = "المراجعة" if i == len(ratings) - 1 else "التالي"
        visible_section(pp).locator(f"button:text-is('{btn}')").click()
        pp.wait_for_timeout(300)
    pp.wait_for_timeout(1000)


def draw(pg, canvas):
    """Sign on a pad with the mouse: a zig-zag across the canvas. Picks the
    draw tab first (a saved signature would otherwise be preselected)."""
    canvas.locator("xpath=ancestor::fieldset[@x-data='signCapture'][1]//button[@data-mode='drawn']").click()
    pg.wait_for_timeout(200)
    canvas.evaluate("e => e.scrollIntoView({block: 'center'})")  # clear of sticky headers
    pg.wait_for_timeout(200)
    box = canvas.bounding_box()
    x0, y0 = box["x"] + 20, box["y"] + box["height"] / 2
    pg.mouse.move(x0, y0)
    pg.mouse.down()
    for i in range(1, 28):
        pg.mouse.move(x0 + i * min(9, (box["width"] - 40) / 28), y0 + (18 if i % 2 else -18), steps=3)
    pg.mouse.up()
    pg.wait_for_timeout(200)


def sign_off(pg, rep="absent"):
    """The review step's sign-off: the inspector draws and agrees; the
    contractor's representative signs now (typed name) or is absent."""
    draw(pg, pg.locator("form[action$='/submit'] canvas").first)
    pg.check("input[name=sig_inspector_consent]")
    if rep == "now":
        pg.check("input[name=rep_choice][value=now]")
        pg.fill("#f_sig_rep_name", "سالم العتيبي")
        pg.locator("fieldset[x-data=repChoice] button[data-mode=typed]").click(); pg.wait_for_timeout(200)
        pg.check("input[name=sig_rep_consent]")
    else:
        pg.check("input[name=rep_choice][value=absent]")
        pg.fill("#f_rep_absent_reason", "غادر الموقع قبل نهاية الفحص")


with sync_playwright() as p:
    browser = p.chromium.launch()
    desk = browser.new_context(viewport={"width": 1366, "height": 900}, locale="ar-SA", accept_downloads=True)
    phone = browser.new_context(viewport={"width": 390, "height": 844}, device_scale_factor=2, locale="ar-SA", is_mobile=True, has_touch=True)
    state = {}

    @step("login page + failed login")
    def s_login():
        pg = desk.new_page(); watch(pg, "anon")
        pg.goto(BASE + "/")  # redirect to login
        shot(pg, "login", full=False)
        pg.fill("#email", EMAIL); pg.fill("#password", "wrong-password")
        pg.click("main button[type=submit]"); pg.wait_for_load_state("networkidle")
        shot(pg, "login-wrong-password", full=False)
        pp = phone.new_page(); watch(pp, "anon-phone")
        pp.goto(BASE + "/login"); shot(pp, "phone-login", full=False); pp.close()
        pg.close()
    s_login()

    page = login(desk, EMAIL, PASSWORD, "admin")
    state["admin_cookies"] = desk.cookies()
    phone.add_cookies(state["admin_cookies"])
    pp = phone.new_page(); watch(pp, "admin-phone")

    @step("empty-ish dashboard + work orders list")
    def s_lists():
        page.goto(BASE + "/"); shot(page, "dashboard-start")
        page.goto(BASE + "/work-orders"); shot(page, "work-orders-list")
        pp.goto(BASE + "/work-orders"); shot(pp, "phone-work-orders")
    s_lists()

    @step("work order form validation")
    def s_wo_invalid():
        page.goto(BASE + "/work-orders/new")
        page.click("main button[type=submit]"); page.wait_for_load_state("networkidle")
        shot(page, "work-order-form-errors")
    s_wo_invalid()

    @step("create work order")
    def s_wo_create():
        page.goto(BASE + "/work-orders/new")
        page.select_option("#f_type", "CM")
        page.fill("#f_ref", REF)
        page.fill("#f_maximo_ref", f"MX-{TAG}")
        page.select_option("#f_priority", "high")
        page.select_option("#f_site_id", index=1)
        page.fill("#f_location", "مخيم 312 — الوحدة الخارجية")
        page.select_option("#f_system_id", index=1); page.select_option("#f_asset_group_id", label="وحدات التكييف المنفصلة")
        page.fill("#f_asset", "AC-MN-0312")
        page.fill("#f_technician", "محمد علي")
        page.fill("#f_planned_date", "2026-11-20")
        page.fill("#f_actual_date", "2026-11-21")
        page.fill("#f_description", "صيانة تصحيحية لوحدة تكييف لا تبرد")
        shot(page, "work-order-form-filled")
        page.click("main button[type=submit]"); page.wait_for_load_state("networkidle")
        state["wo_url"] = page.url
        shot(page, "work-order-created")
        pp.goto(page.url); shot(pp, "phone-work-order")
    s_wo_create()

    @step("duplicate ref rejected")
    def s_wo_dup():
        page.goto(BASE + "/work-orders/new")
        page.fill("#f_ref", REF.lower())
        page.select_option("#f_site_id", index=1); page.select_option("#f_system_id", index=1); page.select_option("#f_asset_group_id", index=1)
        page.click("main button[type=submit]"); page.wait_for_load_state("networkidle")
        shot(page, "work-order-duplicate-ref", full=False)
    s_wo_dup()

    @step("edit work order")
    def s_wo_edit():
        page.goto(state["wo_url"] + "/edit")
        shot(page, "work-order-edit")
        page.fill("#f_technician", "محمد علي — فني تكييف")
        page.click("main button[type=submit]"); page.wait_for_load_state("networkidle")
        shot(page, "work-order-after-edit", full=False)
    s_wo_edit()

    @step("work order: copy, save and add another, admin delete")
    def s_wo_extras():
        page.goto(state["wo_url"])
        page.click("text=نسخ كأمر جديد"); page.wait_for_load_state("networkidle")
        shot(page, "work-order-copy-prefilled")
        page.fill("#f_ref", f"COPY-{TAG}")
        page.click("main button:has-text('حفظ وإضافة آخر')"); page.wait_for_load_state("networkidle")
        shot(page, "work-order-save-and-add-next")
        page.goto(BASE + f"/work-orders?q=COPY-{TAG}")
        page.locator(f"a:has-text('COPY-{TAG}')").locator("visible=true").first.click(); page.wait_for_load_state("networkidle")
        page.click("text=حذف أمر العمل"); page.wait_for_timeout(300)
        shot(page, "work-order-delete-confirm", full=False)
        page.click("main button:has-text('نعم، احذف')"); page.wait_for_load_state("networkidle")
        shot(page, "work-order-deleted", full=False)
    s_wo_extras()

    @step("during inspection on phone (critical fail, finding, photo)")
    def s_during():
        page.goto(state["wo_url"])
        page.click("text=بدء فحص أثناء التنفيذ"); page.wait_for_load_state("networkidle")
        state["during_url"] = page.url
        pp.goto(state["during_url"]); pp.wait_for_load_state("networkidle")
        shot(pp, "phone-during-start", full=False)
        assert pp.locator("summary:has-text('إرشادات الفحص (SOP)')").count() == 1, "the AC list shows its SOP"
        assert visible_section(pp).locator("summary:has-text('كيف أتحقق؟')").is_visible(), "guidance under the criterion"
        # photo on the first criterion
        sec = visible_section(pp)
        sec.locator("input[type=file]").set_input_files({"name": "loto.png", "mimeType": "image/png", "buffer": png_bytes()})
        pp.wait_for_timeout(1200)
        shot(pp, "phone-during-photo-uploaded")
        # wrong file type
        sec.locator("input[type=file]").set_input_files({"name": "note.txt", "mimeType": "text/plain", "buffer": b"not an image"})
        pp.wait_for_timeout(1000)
        shot(pp, "phone-during-bad-file-toast", full=False)
        rate_flow(pp, ["غير مطابق", "مطابق", "مطابق جزئياً", "مطابق", "مطابق", "مطابق"], finding_on=0)
        shot(pp, "phone-during-review")
        # Optional safety report from the review: a near miss, then back here.
        gate = pp.locator("section[x-data=incidentGate]")
        gate.scroll_into_view_if_needed()
        gate.locator("button:has-text('نعم، أبلغ عن حادث')").click(); pp.wait_for_timeout(200)
        shot(pp, "phone-incident-gate", full=False)
        gate.locator("a:has-text('حادث وشيك')").click(); pp.wait_for_load_state("networkidle")
        shot(pp, "phone-incident-form-near-miss")
        pp.click("text=حفظ البلاغ"); pp.wait_for_load_state("networkidle")
        assert pp.locator(".field-error").count() >= 3, "empty near miss is refused"
        shot(pp, "phone-incident-form-errors")
        chip = lambda name, val: pp.locator(f"label.chip:has(input[name={name}][value={val}])").click()
        chip("event_type", "struck_by")
        pp.fill("#f_description", "سقط مفتاح ربط من السقالة بجانب فني يعمل في الأسفل")
        chip("potential_severity", "serious"); chip("likelihood", "likely")
        chip("work_stopped", "yes"); chip("factors", "housekeeping"); chip("factors", "supervision")
        pp.wait_for_timeout(200)
        shot(pp, "phone-incident-form-filled")
        pp.click("text=حفظ البلاغ"); pp.wait_for_load_state("networkidle")
        assert "/inspections/" in pp.url, "saving a report from the review goes back to the inspection"
        assert pp.locator("section[x-data=incidentGate] a:text-matches('INC-')").count() == 1, "the review lists the report"
        shot(pp, "phone-during-review-with-incident")
        pp.click("text=إرسال الفحص"); pp.wait_for_load_state("networkidle")
        assert pp.locator("#sig_inspector_image-error, [id='sig_inspector_image-error']").count() or pp.locator(".field-error").count(), "submit without signing is refused"
        shot(pp, "phone-during-sign-required")
        sign_off(pp, rep="now")
        shot(pp, "phone-during-signed")
        pp.click("text=إرسال الفحص"); pp.wait_for_load_state("networkidle")
        assert "/work-orders/" in pp.url, "signed submit goes back to the work order"
        shot(pp, "phone-after-during-submit")
    s_during()

    @step("submit refused without finding (after fail)")
    def s_after_fail():
        page.goto(state["wo_url"])
        page.locator("button:has-text('بدء فحص بعد التنفيذ')").first.click(); page.wait_for_load_state("networkidle")
        state["after1_url"] = page.url
        pp.goto(state["after1_url"]); pp.wait_for_load_state("networkidle")
        count = pp.locator("nav[aria-label='البنود'] button").count() - 1
        rate_flow(pp, ["غير مطابق"] + ["مطابق"] * (count - 1))
        sign_off(pp)
        pp.click("text=إرسال الفحص"); pp.wait_for_load_state("networkidle")
        shot(pp, "phone-after-submit-refused")
        # add a general finding from the review step, then submit
        box = pp.locator("#finding-box-general")
        box.locator("text=＋ تسجيل ملاحظة / عدم مطابقة").click()
        box.locator("textarea[name=description]").fill("الوحدة لا تصل لدرجة الحرارة المطلوبة")
        box.locator("textarea[name=corrective_action]").fill("إعادة شحن الفريون وفحص الضاغط")
        box.locator("text=حفظ الملاحظة").click(); pp.wait_for_timeout(800)
        # the drawn signature was kept; agreeing again is required
        pp.check("input[name=sig_inspector_consent]")
        pp.click("text=إرسال الفحص"); pp.wait_for_load_state("networkidle")
        assert "/work-orders/" in pp.url, "after fail submitted"
    s_after_fail()

    @step("after re-inspection passes (attempt 2)")
    def s_after_pass():
        page.goto(state["wo_url"])
        page.locator("button:has-text('بدء فحص بعد التنفيذ')").first.click(); page.wait_for_load_state("networkidle")
        pp.goto(page.url); pp.wait_for_load_state("networkidle")
        count = pp.locator("nav[aria-label='البنود'] button").count() - 1
        rate_flow(pp, ["مطابق"] * (count - 1) + ["لا ينطبق"])
        sign_off(pp, rep="now")
        shot(pp, "phone-after2-review")
        pp.click("text=إرسال الفحص"); pp.wait_for_load_state("networkidle")
        assert "/work-orders/" in pp.url, "after pass submitted"
        page.goto(state["wo_url"]); shot(page, "work-order-timeline")
    s_after_pass()

    @step("safety: LTA from the work order, corrective action, close, list")
    def s_incidents():
        page.goto(state["wo_url"])
        page.click("main a:has-text('الإبلاغ عن حادث')"); page.wait_for_load_state("networkidle")
        page.locator("label.chip:has(input[name=kind][value=lta])").click(); page.wait_for_timeout(200)
        chip = lambda name, val: page.locator(f"label.chip:has(input[name={name}][value={val}])").click()
        chip("event_type", "cut")
        page.fill("#f_description", "جرح في اليد أثناء فك غطاء معدني حاد")
        chip("has_injury", "yes"); page.wait_for_timeout(200)
        page.fill("#f_person_name", "مازن الحربي")
        page.fill("#f_person_phone", "0551234567")
        chip("employer", "other"); page.wait_for_timeout(200)
        assert page.locator("#f_employer_other").is_visible(), "«أخرى» opens a text box"
        page.fill("#f_employer_other", "شركة نظافة")
        chip("injury_type", "cut"); chip("body_part", "hand"); chip("treatment", "transfer")
        chip("work_stopped", "yes"); chip("factors", "ppe")
        rows = page.locator("fieldset#f_witness [data-row]")
        rows.nth(0).locator("input[name=witness_name]").fill("عبدالله الزهراني")
        rows.nth(0).locator("input[name=witness_phone]").fill("0551112222")
        page.click("fieldset#f_witness button:has-text('إضافة شاهد')")
        assert rows.count() == 2, "＋ adds a witness row"
        rows.nth(1).locator("input[name=witness_name]").fill("خالد العمري")
        shot(page, "incident-form-lta")
        page.click("text=حفظ البلاغ"); page.wait_for_load_state("networkidle")
        assert "/incidents/" in page.url, "LTA saved"
        state["lta_url"] = page.url
        shot(page, "incident-lta-detail")
        page.click("text=＋ إضافة إجراء تصحيحي")
        page.fill("#f_action_description", "الفني لم يلبس قفازات مقاومة للقطع")
        page.fill("#f_corrective_action", "توفير قفازات وتوعية الفريق قبل البدء")
        page.click("text=إضافة الإجراء"); page.wait_for_load_state("networkidle")
        page.fill("aside #f_days_lost", "")
        page.click("aside button:has-text('إغلاق البلاغ')"); page.wait_for_load_state("networkidle")
        assert page.locator(".field-error").count() >= 1, "closing needs a note and days lost"
        shot(page, "incident-close-errors")
        page.fill("aside #f_days_lost", "3")
        page.fill("aside #f_closure_note", "عاد الفني للعمل بعد 3 أيام ووُفرت القفازات")
        page.click("aside button:has-text('إغلاق البلاغ')"); page.wait_for_load_state("networkidle")
        assert page.locator("aside button:has-text('إعادة فتح')").count() == 1, "LTA closed"
        shot(page, "incident-closed")
        pp.goto(state["lta_url"]); shot(pp, "phone-incident-detail")
        page.goto(BASE + "/incidents"); shot(page, "incidents-list")
        pp.goto(BASE + "/incidents"); shot(pp, "phone-incidents-list")
        page.goto(state["wo_url"]); shot(page, "work-order-with-incidents")
        # A report without a work order: lost time, nobody hurt, outside contractor, police report.
        page.goto(BASE + "/incidents"); page.click("main a:has-text('＋ بلاغ سلامة')"); page.wait_for_load_state("networkidle")
        page.locator("label.chip:has(input[name=kind][value=lta])").click(); page.wait_for_timeout(200)
        page.select_option("#f_site_id", index=1)
        page.select_option("#f_contractor_id", "other"); page.wait_for_timeout(200)
        page.fill("#f_contractor_other", "مؤسسة الضيافة")
        chip("event_type", "fire"); chip("has_injury", "no"); chip("work_stopped", "yes")
        page.fill("#f_description", "دخان من لوحة توزيع وإخلاء ساعتين")
        page.select_option("#f_ext_issuer", "police")
        page.fill("#f_ext_report_no", "445/1448")
        page.set_input_files("#f_ext_file", files=[{"name": "police.pdf", "mimeType": "application/pdf", "buffer": b"%PDF-1.4\n%%EOF\n"}])
        shot(page, "incident-form-standalone")
        page.click("text=حفظ البلاغ"); page.wait_for_load_state("networkidle")
        assert "/incidents/" in page.url and "new" not in page.url, "standalone report saved"
        assert page.locator("#external li").count() == 1, "external report listed"
        shot(page, "incident-standalone-detail")
        pp.goto(BASE + "/incidents/new"); shot(pp, "phone-incident-form-standalone")
    s_incidents()

    @step("inspection read-only summary")
    def s_summary():
        page.goto(state["during_url"]); shot(page, "during-summary-desktop")
        pp.goto(state["during_url"]); shot(pp, "phone-during-summary")
    s_summary()

    @step("findings: list, edit validation, close, reopen, close")
    def s_findings():
        page.goto(BASE + "/findings"); shot(page, "findings-open")
        pp.goto(BASE + "/findings"); shot(pp, "phone-findings")
        page.locator("a:has-text('تحديث')").first.click(); page.wait_for_load_state("networkidle")
        shot(page, "finding-edit")
        page.click("button:has-text('تعديل البيانات')"); page.wait_for_timeout(200)
        page.fill("#f_description", "")
        page.locator("main form button:has-text('حفظ التعديلات')").click(); page.wait_for_load_state("networkidle")
        shot(page, "finding-edit-errors", full=False)
        page.fill("#f_description", "الفني فتح اللوحة دون تطبيق العزل والإقفال (LOTO)")
        page.locator("main form button:has-text('حفظ التعديلات')").click(); page.wait_for_load_state("networkidle")
        page.locator("button:has-text('إغلاق الملاحظة')").click(); page.wait_for_load_state("networkidle")
        shot(page, "finding-close-needs-note", full=False)
        page.fill("#f_closure_note", "تم تطبيق LOTO وتوقيع محضر توعية")
        page.locator("button:has-text('إغلاق الملاحظة')").click(); page.wait_for_load_state("networkidle")
        shot(page, "work-order-after-close-1")
        # close the second open finding → work order should become معتمد
        page.goto(BASE + "/findings")
        while page.locator("a:has-text('تحديث')").count():
            page.locator("a:has-text('تحديث')").first.click(); page.wait_for_load_state("networkidle")
            page.fill("#f_closure_note", "تمت المعالجة والتحقق")
            page.locator("button:has-text('إغلاق الملاحظة')").click(); page.wait_for_load_state("networkidle")
            page.goto(BASE + "/findings")
        page.goto(state["wo_url"]); shot(page, "work-order-accepted")
        page.goto(BASE + "/findings?scope=closed"); shot(page, "findings-closed")
        page.locator("a:has-text('عرض')").first.click(); page.wait_for_load_state("networkidle")
        shot(page, "finding-closed-view")
    s_findings()

    @step("محضر إثبات حالة: from the work order, refused by the rep, print")
    def s_record():
        page.goto(state["wo_url"])
        page.click("main a:has-text('تحرير محضر')"); page.wait_for_load_state("networkidle")
        page.click("main button:has-text('حفظ المحضر')"); page.wait_for_load_state("networkidle")
        assert page.locator(".field-error").count() >= 1, "an empty record is refused"
        page.locator("label.chip:has(input[name=violation_type][value=other])").click(); page.wait_for_timeout(200)
        assert page.locator("#f_violation_type_other").is_visible(), "«أخرى» opens a text box"
        page.fill("#f_violation_type_other", "فتح لوحة كهربائية دون عزل")
        page.fill("#f_description", "شوهد الفني يفتح اللوحة الرئيسية دون عزل أو إقفال، وبدون قفازات معزولة")
        rows = page.locator("fieldset#f_witness [data-row]")
        rows.nth(0).locator("input[name=witness_name]").fill("ياسر الحربي")
        rows.nth(0).locator("input[name=witness_phone]").fill("0553334444")
        shot(page, "record-form")
        page.click("main button:has-text('حفظ المحضر')"); page.wait_for_load_state("networkidle")
        assert "/records/" in page.url and "new" not in page.url, "record saved"
        rec = page.url
        draw(page, page.locator("form[action$='/sign'] canvas").first)
        page.check("input[name=sig_inspector_consent]")
        page.check("input[name=rep_choice][value=absent]")
        page.fill("#f_rep_absent_reason", "رفض الممثل التوقيع وقال إن الفني من مقاول الباطن")
        page.click("main button:has-text('توقيع المحضر')"); page.wait_for_load_state("networkidle")
        assert page.locator("text=رفض").count() > 0, "the refusal is on the signed record"
        shot(page, "record-signed")
        pp.goto(rec); shot(pp, "phone-record")
        page.goto(rec + "/print"); shot(page, "record-print")
        page.goto(BASE + "/records"); shot(page, "records-list", full=False)
    s_record()

    @step("e-signatures: quality approval, verify page, saved signature")
    def s_esign():
        page.goto(state["wo_url"])
        card = page.locator("#approval")
        card.locator("button:has-text('اعتماد أمر العمل')").click(); page.wait_for_load_state("networkidle")
        assert page.locator("#approval .field-error").count() >= 1, "approval needs a signature and consent"
        draw(page, page.locator("#approval canvas"))
        page.check("input[name=sig_approval_consent]")
        shot(page, "approval-signing", full=False)
        page.locator("#approval button:has-text('اعتماد أمر العمل')").click(); page.wait_for_load_state("networkidle")
        assert page.locator("#approval img[src^='/signatures/']").count() == 1, "approval signature shown"
        shot(page, "work-order-approved")
        page.locator("#approval a[href^='/verify/']").click(); page.wait_for_load_state("networkidle")
        assert "توقيع سليم" in page.content(), "the approval verifies"
        shot(page, "verify-valid")
        pp.goto(page.url); shot(pp, "phone-verify")
        page.goto(BASE + "/verify?code=nope"); shot(page, "verify-bad-code", full=False)
        # inspection summary: signatures and the GPS card
        page.goto(state["during_url"]); shot(page, "inspection-signatures")
        # saved signature: type the name, save, then it is offered when signing
        page.goto(BASE + "/account/security")
        sig = page.locator("#my-signature")
        if not sig.locator("details").get_attribute("open") and sig.locator("details").get_attribute("open") != "":
            sig.locator("details summary").click(); page.wait_for_timeout(300)  # already has one: "change signature"
        sig.locator("button[data-mode=typed]").click(); page.wait_for_timeout(300)
        sig.locator("button:has-text('حفظ التوقيع')").click(); page.wait_for_load_state("networkidle")
        assert page.locator("#my-signature img[src^='/account/signature.png']").count() == 1, "saved signature shown"
        shot(page, "account-saved-signature", full=False)
    s_esign()

    @step("work order list filters (htmx)")
    def s_filters():
        page.goto(BASE + "/work-orders")
        page.fill("#flt_q", REF); page.wait_for_timeout(900)
        shot(page, "work-orders-search")
        page.select_option("#flt_status", "accepted"); page.wait_for_timeout(900)
        shot(page, "work-orders-filter-accepted", full=False)
    s_filters()

    @step("dashboard with data + filters")
    def s_dash():
        page.goto(BASE + "/"); shot(page, "dashboard")
        page.select_option("#flt_stage", "after"); page.wait_for_timeout(1000)
        shot(page, "dashboard-after-only")
        page.goto(BASE + "/?result=fail"); shot(page, "dashboard-fail-only")
        pp.goto(BASE + "/"); shot(pp, "phone-dashboard")
    s_dash()

    @step("print report")
    def s_print():
        # leave one open finding (on a during draft) so the report's findings table has a row
        page.goto(state["wo_url"])
        if page.locator("button:has-text('فحص إضافي')").is_visible():
            page.click("button:has-text('فحص إضافي')"); page.wait_for_timeout(200)  # accepted orders fold the start cards
        page.locator("button:has-text('بدء فحص أثناء التنفيذ')").locator("visible=true").first.click(); page.wait_for_load_state("networkidle")
        page.click("nav[aria-label='البنود'] >> text=مراجعة"); page.wait_for_timeout(1200)
        box = page.locator("#finding-box-general")
        box.locator("text=＋ تسجيل ملاحظة / عدم مطابقة").click()
        box.locator("textarea[name=description]").fill("سلم الوصول للوحدة الخارجية غير مثبت")
        box.locator("textarea[name=corrective_action]").fill("تثبيت السلم وتوفير حزام أمان")
        box.locator("input[name=owner]").fill("مشرف السلامة")
        box.locator("input[name=due_date]").fill("2026-11-01")
        box.locator("input[name=critical]").check()
        box.locator("text=حفظ الملاحظة").click(); page.wait_for_timeout(800)
        page.goto(BASE + "/reports/print"); shot(page, "print-report")
        page.emulate_media(media="print"); shot(page, "print-report-print-media"); page.emulate_media(media="screen")
    s_print()

    @step("work order print: single record and filtered batch")
    def s_wo_print():
        # The page opens the print dialog itself; stub it so the run doesn't block.
        page.add_init_script("window.print = () => { window.__printed = true }")
        pp.add_init_script("window.print = () => { window.__printed = true }")
        page.goto(state["wo_url"])
        with page.context.expect_page() as tab:
            page.locator("main a:has-text('طباعة')").first.click()
        pr = tab.value; watch(pr, "print-one"); pr.wait_for_load_state("networkidle")
        pr.add_init_script("window.print = () => {}")
        assert pr.locator("article.sheet").count() == 1, "single print must render one sheet"
        shot(pr, "print-work-order")
        pr.emulate_media(media="print"); shot(pr, "print-work-order-media-print"); pr.close()
        page.goto(BASE + "/work-orders?priority=high"); page.wait_for_load_state("networkidle")
        shot(page, "work-orders-print-button", full=False)
        href = page.locator("a:has-text('طباعة النتائج')").get_attribute("href")
        assert "priority=high" in href, f"print link must carry the filters: {href}"
        page.goto(BASE + href); page.wait_for_load_state("networkidle")
        total = page.locator("article.sheet").count()
        assert total >= 1, "filtered print rendered no sheets"
        shot(page, "print-filtered", full=False)
        page.goto(BASE + "/work-orders/print?q=__no_such_ref__"); shot(page, "print-empty", full=False)
        pp.goto(state["wo_url"].replace("/work-orders/", "/work-orders/") + "/print"); shot(pp, "phone-print-work-order", full=False)
    s_wo_print()

    @step("data page: template download, import, export")
    def s_data():
        page.goto(BASE + "/data"); shot(page, "data-page")
        with page.expect_download() as d:
            page.click("text=تنزيل قالب أوامر العمل")
        tpl = f"/tmp/template-{TAG}.xlsx"
        d.value.save_as(tpl)
        import openpyxl  # installed by the just recipe
        wb = openpyxl.load_workbook(tpl)
        ws = wb["أوامر العمل"]
        ws.append([f"IMP-{TAG}-1", "صيانة وقائية", "عرفات", "", "الكهرباء", "لوحة 7", f"مؤسسة تجريبية {TAG}", "", "متوسط", "05/11/2026", "06/11/2026", "صيانة دورية"])
        ws.append([f"IMP-{TAG}-2", "أمر عمل", "موقع جديد {TAG}", "", "المصاعد", "", "", "", "طارئ", "31/02/2026", "", ""])
        ws.append(["", "أمر عمل", "منى"])
        buf = io.BytesIO(); wb.save(buf)
        page.set_input_files("#import_file", {"name": "work-orders.xlsx", "mimeType": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "buffer": buf.getvalue()})
        page.click("main form button:has-text('استيراد')"); page.wait_for_load_state("networkidle")
        page.locator("details summary").first.click() if page.locator("details:not([open]) summary").count() else None
        shot(page, "import-work-orders-result")

        # unrecognised file
        bad = openpyxl.Workbook(); bad.active.append(["foo", "bar"]); b2 = io.BytesIO(); bad.save(b2)
        page.set_input_files("#import_file", {"name": "random.xlsx", "mimeType": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "buffer": b2.getvalue()})
        page.click("main form button:has-text('استيراد')"); page.wait_for_load_state("networkidle")
        shot(page, "import-unrecognised", full=False)

        with page.expect_download() as d:
            page.click("text=تصدير كل البيانات (Excel)")
        xp = f"/tmp/export-{TAG}.xlsx"
        d.value.save_as(xp)
        xw = openpyxl.load_workbook(xp)
        sheets = xw.sheetnames
        ins = xw["الفحوصات"]
        hdr = [c.value for c in ins[1]]
        print("EXPORT sheets:", sheets, "| inspections rows:", ins.max_row - 1, "| first headers:", hdr[:14])
        import zipfile  # openpyxl drops images without Pillow, so look inside the file
        media = [n for n in zipfile.ZipFile(xp).namelist() if n.startswith("xl/media/")]
        print("EXPORT embedded images:", media, "| criteria sheet rows:", xw["المعايير"].max_row if "المعايير" in sheets else "MISSING")
        fs = xw["الملاحظات"]
        due_types = {type(fs.cell(row=r, column=11).value).__name__ for r in range(2, fs.max_row + 1) if fs.cell(row=r, column=11).value not in (None, "")}
        print("EXPORT non-empty due date cell types:", due_types or "none")
        print("EXPORT first data row:", [c.value for c in ins[2]][:16])
    s_data()

    @step("admin: lookups, users, checklists")
    def s_admin():
        page.goto(BASE + "/admin"); shot(page, "admin-home")
        page.goto(BASE + "/admin/lookups/sites"); shot(page, "admin-sites")
        assert page.locator("tbody tr").count() == 4, "the four sites"
        assert page.locator("input[name=lat]").count() == 0, "sites carry no map pins"
        page.click("main form button:has-text('إضافة')"); page.wait_for_load_state("networkidle")
        shot(page, "admin-site-required", full=False)
        # Asset groups from an Excel list: a title row, a new name, a repeat.
        import openpyxl
        page.goto(BASE + "/admin/lookups/asset-groups")
        page.click("text=إضافة عدة مجموعات من ملف Excel")
        with page.expect_download() as d:
            page.click("text=تنزيل ملف فارغ للتعبئة")
        agp = f"/tmp/asset-groups-{TAG}.xlsx"; d.value.save_as(agp)
        wb = openpyxl.load_workbook(agp); ws = wb.active
        ws.append([f"مضخات تجريبية {TAG}", f"Test pumps {TAG}"]); ws.append([f"مضخات تجريبية {TAG}"]); ws.append(["", ""])
        buf = io.BytesIO(); wb.save(buf)
        page.set_input_files("#ag_file", {"name": "asset-groups.xlsx", "mimeType": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "buffer": buf.getvalue()})
        page.click("main form button:has-text('استيراد')"); page.wait_for_load_state("networkidle")
        assert page.locator(f"input[value='مضخات تجريبية {TAG}']").count() == 1, "imported asset group listed once"
        shot(page, "admin-asset-groups-imported", full=False)
        page.goto(BASE + "/admin/lookups/contractors")
        page.fill("#f_name", f"مؤسسة الريان {TAG}"); page.fill("#f_contact_name", "خالد"); page.fill("#f_phone", "0555555555")
        page.click("main form button:has-text('إضافة')"); page.wait_for_load_state("networkidle")
        shot(page, "admin-contractors")
        page.goto(BASE + "/admin/users"); shot(page, "admin-users")
        page.fill("#f_name", "مشاهد تجريبي"); page.fill("#f_email", f"viewer{TAG}@kidana.local"); page.select_option("#f_role", "viewer")
        page.fill("#f_password", "viewer-password-1")
        page.click("main form button:has-text('إضافة مستخدم')"); page.wait_for_load_state("networkidle")
        shot(page, "admin-user-created", full=False)
        page.fill("#f_name", "مدقق تجريبي"); page.fill("#f_email", f"insp{TAG}@kidana.local"); page.select_option("#f_role", "inspector")
        page.click("main form button:has-text('إضافة مستخدم')"); page.wait_for_load_state("networkidle")
        shot(page, "admin-user-generated-password", full=False)
        page.goto(BASE + "/admin/checklists"); shot(page, "admin-checklists")
        page.goto(BASE + "/admin/checklists")
        page.locator("a:has-text('تعديل البنود')").first.click(); page.wait_for_load_state("networkidle")
        shot(page, "admin-checklist-new-version")
        assert "من 100" in page.locator("[data-ok]").inner_text(), "live total shown"
        page.fill("input[name=weight_1]", "٥")
        assert "أضف" in page.locator("[data-ok]").inner_text() or "أنقص" in page.locator("[data-ok]").inner_text(), "live total reacts (Arabic digits too)"
        shot(page, "admin-checklist-weight-total", full=False)
        page.fill("input[name=weight_0]", "0")
        page.fill("input[name=code_6]", "D1"); page.fill("input[name=label_6]", "بند مكرر")
        page.locator("main form button:has-text('حفظ الإصدار')").click(); page.wait_for_load_state("networkidle")
        shot(page, "admin-checklist-errors")
        pp.goto(BASE + "/admin/checklists"); shot(pp, "phone-admin-checklists")
        # A new checklist for the camp systems, separate from the general one.
        # Only one active checklist may cover a system, so stop any camps
        # checklist an earlier run left behind (this also exercises «إيقاف»).
        def stop_camps():
            page.goto(BASE + "/admin/checklists")
            cards = page.locator("article.card", has=page.locator("a:has-text('المخيمات')")).filter(has=page.locator("button:has-text('إيقاف')"))
            while cards.count():
                card = cards.first
                card.locator("button:has-text('إيقاف')").click()
                card.locator("button:has-text('نعم، أوقفها')").click(); page.wait_for_load_state("networkidle")
        stop_camps()
        page.goto(BASE + "/admin/checklists")
        page.select_option("#nc_stage", "after"); page.click("#new-checklist button[type=submit]"); page.wait_for_load_state("networkidle")
        page.fill("#cl_name", f"المخيمات {TAG}")
        for box in page.locator("input[name=system_id]").all():
            if "مخيمات" in box.locator("xpath=..").inner_text():
                box.check()
        shot(page, "admin-checklist-new")
        page.locator("main form button:has-text('إنشاء القائمة')").click(); page.wait_for_load_state("networkidle")
        assert "/admin/checklists/" in page.url, "camps checklist created"
        page.goto(BASE + "/admin/checklists"); shot(page, "admin-checklists-families")
        stop_camps()
        assert page.locator("article.card", has=page.locator(f"a:has-text('المخيمات {TAG}')")).locator("text=موقوفة").count() == 1, "camps checklist stopped"
        page.goto(BASE + "/admin/sla"); page.fill("input[name=w_after]", "30")
        page.click("main form button:has-text('حفظ')"); page.wait_for_load_state("networkidle")
        assert page.locator("[data-errors]").count() == 1, "weights not totalling 100 are refused"
        shot(page, "admin-sla-weights-error", full=False)
    s_admin()

    @step("account: password page validation")
    def s_account():
        page.goto(BASE + "/account/password")
        page.fill("#f_current", "nope"); page.fill("#f_new", "short"); page.fill("#f_confirm", "x")
        page.click("main form button[type=submit]"); page.wait_for_load_state("networkidle")
        shot(page, "password-errors", full=False)
    s_account()

    @step("errors: 404")
    def s_errors():
        page.goto(BASE + "/work-orders/999999"); shot(page, "404-work-order", full=False)
        page.goto(BASE + "/nope"); shot(page, "404-page", full=False)
    s_errors()

    @step("viewer role is read-only")
    def s_viewer():
        vctx = browser.new_context(viewport={"width": 1366, "height": 900}, locale="ar-SA")
        vp = login(vctx, f"viewer{TAG}@kidana.local", "viewer-password-1", "viewer")
        shot(vp, "viewer-dashboard", full=False)
        vp.goto(state["wo_url"]); shot(vp, "viewer-work-order")
        vp.goto(BASE + "/data"); shot(vp, "viewer-data-export-only", full=False)
        vp.goto(BASE + "/work-orders/new"); shot(vp, "viewer-403", full=False)
        vp.goto(BASE + "/admin"); shot(vp, "viewer-admin-403", full=False)
        vctx.close()
    s_viewer()

    @step("english: key screens in LTR")
    def s_english():
        ectx = browser.new_context(viewport={"width": 1366, "height": 900}, locale="en-US")
        ectx.add_cookies([{"name": "lang", "value": "en", "url": BASE}])
        ep = login(ectx, EMAIL, PASSWORD, "admin-en")
        assert ep.evaluate("document.documentElement.dir") == "ltr", "English must be LTR"
        for name, path in [("en-dashboard", "/"), ("en-work-orders", "/work-orders"), ("en-findings", "/findings?scope=all"),
                           ("en-tasks", "/my/tasks"), ("en-contractors", "/contractors"), ("en-admin", "/admin"),
                           ("en-verify", "/verify"), ("en-account-signature", "/account/security"), ("en-work-order-new", "/work-orders/new")]:
            ep.goto(BASE + path); ep.wait_for_load_state("networkidle"); shot(ep, name, full=False)
        ep.goto(state["wo_url"]); shot(ep, "en-work-order")
        ep.locator("header form[action='/lang'] button").click(); ep.wait_for_load_state("networkidle")
        assert ep.evaluate("document.documentElement.dir") == "rtl", "toggle back to Arabic"
        ectx.close()
    s_english()

    @step("new screens: tasks, notifications, assets, scorecards, search, settings")
    def s_new_screens():
        for name, path in [("tasks", "/my/tasks"), ("notifications", "/notifications"), ("assets", "/assets"),
                           ("contractors", "/contractors"), ("search", "/search?q=DEMO"),
                           ("admin-sla", "/admin/sla"), ("admin-audit", "/admin/audit"), ("admin-api", "/admin/api"),
                           ("account-security", "/account/security")]:
            page.goto(BASE + path); page.wait_for_load_state("networkidle"); shot(page, name, full=False)
        page.goto(BASE + "/assets"); page.locator("#assets-results a[href^='/assets/']").first.click(); page.wait_for_load_state("networkidle")
        shot(page, "asset-page")
        page.goto(state["wo_url"]); shot(page, "work-order-history")
        pp.goto(BASE + "/my/tasks"); shot(pp, "phone-tasks", full=False)
        pp.locator("nav button:has-text('المزيد')").click(); pp.wait_for_timeout(300); shot(pp, "phone-more-menu", full=False)
    s_new_screens()

    @step("2FA: enable with a code from the secret")
    def s_2fa():
        import base64, hashlib, hmac, struct as st, time as tm, re as rx
        def totp(secret):
            key = base64.b32decode(secret + "=" * (-len(secret) % 8))
            msg = st.pack(">Q", int(tm.time()) // 30)
            h = hmac.new(key, msg, hashlib.sha1).digest()
            o = h[-1] & 15
            return "%06d" % ((st.unpack(">I", h[o:o + 4])[0] & 0x7FFFFFFF) % 1000000)
        tctx = browser.new_context(viewport={"width": 1366, "height": 900}, locale="ar-SA")
        tp = login(tctx, f"viewer{TAG}@kidana.local", "viewer-password-1", "viewer-2fa")
        tp.goto(BASE + "/account/security"); tp.click("text=تفعيل التحقق بخطوتين"); tp.wait_for_load_state("networkidle")
        shot(tp, "2fa-setup", full=False)
        secret = rx.search(r"[A-Z2-7]{16,}", tp.locator("code").inner_text()).group(0)
        tp.fill("#code", totp(secret)); tp.click("text=تأكيد وتفعيل"); tp.wait_for_load_state("networkidle")
        assert tp.locator("li.font-mono, ul.font-mono li").count() == 8, "recovery codes shown"
        shot(tp, "2fa-recovery-codes", full=False)
        tctx.close()
        lctx = browser.new_context(viewport={"width": 390, "height": 844}, locale="ar-SA")
        lp = lctx.new_page(); watch(lp, "2fa-login")
        lp.goto(BASE + "/login"); lp.fill("#email", f"viewer{TAG}@kidana.local"); lp.fill("#password", "viewer-password-1")
        lp.click("main button[type=submit]"); lp.wait_for_load_state("networkidle")
        assert "/login/2fa" in lp.url, "second step"
        shot(lp, "2fa-login-step", full=False)
        lp.fill("#code", totp(secret)); lp.click("main button[type=submit]"); lp.wait_for_load_state("networkidle")
        assert "/login" not in lp.url, "signed in after the code"
        lctx.close()
    s_2fa()

    @step("offline: a rating saved offline reaches the server")
    def s_offline():
        octx = browser.new_context(viewport={"width": 390, "height": 844}, locale="ar-SA",
                                   geolocation={"latitude": 21.4133, "longitude": 39.8933}, permissions=["geolocation"])
        op = login(octx, EMAIL, PASSWORD, "offline")
        op.goto(BASE + "/work-orders/new")
        op.select_option("#f_type", "CM"); op.fill("#f_ref", f"OFF-{TAG}")
        op.select_option("#f_site_id", index=1); op.select_option("#f_system_id", index=1); op.select_option("#f_asset_group_id", index=1)
        op.click("main button[type=submit]"); op.wait_for_load_state("networkidle")
        op.click("text=بدء فحص أثناء التنفيذ"); op.wait_for_load_state("networkidle")
        op.reload(); op.wait_for_load_state("networkidle"); op.wait_for_timeout(800)
        octx.set_offline(True)
        visible_section(op).locator("label.rate:has(span:text-is('مطابق'))").click(); op.wait_for_timeout(1200)
        assert "(1)" in op.locator("[x-data=offlineStatus]").inner_text(), "offline banner counts the queued save"
        shot(op, "offline-banner", full=False)
        octx.set_offline(False); op.wait_for_timeout(1500); op.evaluate("window.kqQueue.replay()"); op.wait_for_timeout(2000)
        assert op.evaluate("window.kqQueue.count") == 0, "queue flushed"
        op.reload(); op.wait_for_load_state("networkidle")
        assert op.locator("input[type=radio]:checked").count() >= 1, "rating saved on the server"
        octx.close()
    s_offline()

    @step("الفرضيات: seasonal evaluator on the phone, no-show, dashboard, library")
    def s_drills():
        import datetime
        until = (datetime.date.today() + datetime.timedelta(days=30)).isoformat()
        page.goto(BASE + "/admin/users")
        page.fill("#f_name", "مقيّم فرضيات تجريبي"); page.fill("#f_email", f"frd{TAG}@kidana.local")
        page.select_option("#f_role", "drill_evaluator"); page.fill("#f_active_until", until); page.fill("#f_password", "drill-password-1")
        page.click("main form button:has-text('إضافة مستخدم')"); page.wait_for_load_state("networkidle")
        fctx = browser.new_context(viewport={"width": 390, "height": 844}, device_scale_factor=2, locale="ar-SA", is_mobile=True, has_touch=True)
        fp = login(fctx, f"frd{TAG}@kidana.local", "drill-password-1", "drill-evaluator")
        assert fp.url.endswith("/drills/mine"), f"evaluator lands on their فرضيات, got {fp.url}"
        assert fp.locator("a[href='/work-orders']").count() == 0, "no quality pages in the nav"
        shot(fp, "drills-mine-phone")
        assert fp.goto(BASE + "/work-orders").status == 403, "quality pages are closed to the evaluator"

        def new_drill():
            fp.goto(BASE + "/drills/new")
            # A scenario that needs no power or water: the seed's mist water isn't in yet.
            fp.select_option("#f_scenario_id", fp.locator("#f_scenario_id option", has_text="اندلاع حريق").first.get_attribute("value")); fp.select_option("#f_site_id", index=1); fp.select_option("#f_contractor_id", index=1)
            fp.fill("#f_location", "مخيم 7")
            fp.click("main form button:has-text('متابعة')"); fp.wait_for_load_state("networkidle")
            assert "/drills/" in fp.url and "new" not in fp.url, "drill created"

        def stamp(key):  # htmx swaps the clock card; wait for the stamped button to go
            fp.click(f"#drill-times button[name=stamp][value={key}]")
            fp.wait_for_selector(f"#drill-times button[name=stamp][value={key}]", state="detached")

        def saved(action, part):  # an htmx autosave: wait for its response
            try:
                with fp.expect_response(lambda res: part in res.url and res.request.method == "POST", timeout=10000):
                    action()
            except Exception:
                shot(fp, "drill-save-timeout")
                raise AssertionError(f"no response from {part} at {fp.url}")

        new_drill()
        shot(fp, "drill-new-run-phone")
        stamp("reported")
        # Correct the times as hours:minutes and save once.
        fp.click("#drill-times summary:has-text('تصحيح الأوقات')")
        fp.fill("#drill-times input[name=response]", "0:20")
        fp.locator("#drill-times button[data-target=response][data-step='5']").click()
        fp.fill("#drill-times input[name=repair]", "0:45")
        assert "1:10" in fp.locator("#drill-times [x-text=total]").inner_text(), "restoration time adds up live"
        shot(fp, "drill-time-editor-phone")
        with fp.expect_response(lambda res: "/times" in res.url and res.request.method == "POST"):
            fp.click("#drill-times button:has-text('حفظ الأوقات')")
        fp.wait_for_timeout(300)
        assert fp.locator("#drill-times .text-green").count() == 3, "three times saved from the editor"
        crits = fp.locator("article.drill-crit")
        for i in range(crits.count()):
            c = crits.nth(i)
            if i == 0:
                saved(lambda: c.locator("label.chip-fail").click(), "/results/")
                saved(lambda: c.locator(".drill-reasons label.chip:has-text('نقص الأدوات والمعدات')").click(), "/results/")
            elif i == 1:
                saved(lambda: c.locator("label.chip-partial").click(), "/results/")
                c.locator("input[name=note]").fill("وصل الفريق بلا لوحات تحذير")
                saved(lambda: c.locator("input[name=note]").blur(), "/results/")
            else:
                saved(lambda: c.locator("label.drill-done").click(), "/results/")
        assert crits.nth(0).locator(".drill-reasons").is_visible(), "reasons show for «لم يتم»"
        assert not crits.nth(2).locator(".drill-reasons").is_visible(), "no reasons for «تم»"
        fp.fill("#f_ticket_no", "880123")
        saved(lambda: fp.locator("#f_ticket_no").dispatch_event("change"), "/details")
        # «لم يتم» needs a photo on its criterion; the fault itself goes «قبل المعالجة».
        crits.nth(0).locator("summary:has-text('صورة لهذا المعيار')").click()
        crits.nth(0).locator("input[type=file]").set_input_files({"name": "fault.png", "mimeType": "image/png", "buffer": png_bytes()})
        crits.nth(0).locator("img").first.wait_for()
        fp.set_input_files("#drill-photos-0-before input[type=file]", {"name": "before.png", "mimeType": "image/png", "buffer": png_bytes()})
        fp.wait_for_selector("#drill-photos-0-before img")
        shot(fp, "drill-filled-phone")
        fp.click("button:has-text('إرسال الفرضية')"); fp.wait_for_load_state("networkidle")
        assert fp.locator("text=اجتازت").count() + fp.locator("text=لم تجتز").count() > 0, "the drill is sent and scored"
        shot(fp, "drill-result-phone")

        new_drill()
        stamp("reported")
        fp.click("#drill-times button:has-text('المقاول لم يحضر')"); fp.click("#drill-times button:has-text('نعم')")
        fp.wait_for_load_state("networkidle")
        assert fp.locator("text=سُجّل أن المقاول لم يحضر.").count() == 1, "no-show recorded"
        fp.click("button:has-text('إرسال الفرضية')"); fp.wait_for_load_state("networkidle")
        assert fp.locator("text=لم تجتز").count() > 0, "a no-show fails"
        shot(fp, "drill-no-show-phone")
        fctx.close()

        page.goto(BASE + "/drills"); page.wait_for_load_state("networkidle"); shot(page, "drills-dashboard")
        page.goto(BASE + "/drills/list"); shot(page, "drills-list", full=False)
        page.goto(BASE + "/drill-scenarios"); shot(page, "drill-scenarios", full=False)
        page.locator("tbody a").first.click(); page.wait_for_load_state("networkidle"); shot(page, "drill-scenario-edit")
        # Weights must add up to 100: a wrong total is refused, «توزيع بالتساوي» fixes it live.
        page.locator("input[name=crit_weight]").first.fill("99")
        page.locator("input[name=crit_weight]").first.dispatch_event("input")
        assert "text-fail" in (page.locator("[x-data=criteriaEditor] span[x-text]").first.get_attribute("class") or ""), "live total turns red"
        page.click("main form button[type=submit]:has-text('حفظ')"); page.wait_for_load_state("networkidle")
        assert page.locator("text=مجموع الأوزان").count() > 0, "a total other than 100 is refused"
        page.click("button:has-text('توزيع بالتساوي')"); page.wait_for_timeout(200)
        assert "text-green" in (page.locator("[x-data=criteriaEditor] span[x-text]").first.get_attribute("class") or ""), "even split totals 100"
        shot(page, "drill-scenario-weights")
        page.goto(BASE + "/drill-plans"); shot(page, "drill-plans", full=False)
        pp.goto(BASE + "/drill-plans"); shot(pp, "phone-drill-plans", full=False)
        page.goto(BASE + "/drill-plans/import"); shot(page, "drill-plans-import", full=False)
        # Service availability: power ten days out blocks a power scenario, then put back.
        page.goto(BASE + "/drill-utilities"); shot(page, "drill-utilities")
        power = page.locator("form[action^='/drill-utilities/']").filter(has_text="الكهرباء").first
        old = power.locator("input[name=available_from]").input_value()
        later = (datetime.date.today() + datetime.timedelta(days=10)).isoformat()
        power.locator("input[name=available_from]").fill(later)
        power.locator("button:has-text('حفظ')").click(); page.wait_for_load_state("networkidle")
        page.goto(BASE + "/drills/new")
        opt = page.locator("#f_scenario_id option", has_text="الكهرباء").first.get_attribute("value")
        page.select_option("#f_scenario_id", opt); page.select_option("#f_site_id", index=1)
        page.click("main form button:has-text('متابعة')"); page.wait_for_load_state("networkidle")
        assert page.locator("text=لا يمكن تنفيذ هذه الفرضية قبل توفر الكهرباء").count() > 0, "a power drill waits for power"
        shot(page, "drill-blocked-by-power")
        page.goto(BASE + "/drill-utilities")
        power = page.locator("form[action^='/drill-utilities/']").filter(has_text="الكهرباء").first
        power.locator("input[name=available_from]").fill(old)
        power.locator("button:has-text('حفظ')").click(); page.wait_for_load_state("networkidle")
        page.goto(BASE + "/contractors"); shot(page, "contractors-with-drills", full=False)
    s_drills()

    @step("user menu + logout")
    def s_logout():
        page.goto(BASE + "/")
        page.locator("header button[aria-haspopup]").click(); page.wait_for_timeout(300)
        shot(page, "user-menu", full=False)
        page.click("text=تسجيل الخروج"); page.wait_for_load_state("networkidle")
        shot(page, "after-logout", full=False)
    s_logout()

    browser.close()

print("\n==== FAILED STEPS ====")
print("\n".join(failures) if failures else "none")
print("==== CONSOLE / NETWORK PROBLEMS ====")
print("\n".join(problems) if problems else "none")
