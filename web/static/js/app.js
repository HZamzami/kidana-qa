// Kidana Quality — client behaviour.
// Alpine runs in its CSP build (no eval), so components are registered here
// with Alpine.data() and templates only reference their properties/methods.
// htmx handles server round-trips; Alpine handles local UI state.

document.addEventListener("alpine:init", () => {
  // ------------------------------------------------------------------ inspection flow
  // Reads criteria weights from data-criteria (JSON) and keeps a live score.
  // The server recomputes the score on save; this is only a preview.
  Alpine.data("inspection", () => ({
    step: 0,
    total: 0,
    criteria: [], // [{id, weight, critical, rating}]

    init() {
      this.criteria = JSON.parse(this.$el.dataset.criteria || "[]");
      this.total = this.criteria.length;
      const firstUnrated = this.criteria.findIndex((c) => !c.rating);
      this.step = firstUnrated === -1 ? this.total : firstUnrated; // all rated → review
      this.$watch("step", (v) => {
        window.scrollTo({ top: 0, behavior: "smooth" });
        // Re-render the review step from the server so it reflects autosaved ratings.
        if (v >= this.total) htmx.trigger("#review-body", "refresh");
      });
    },

    // Called from a rating radio's change event (data-criterion on the input).
    rate(ev) {
      const id = Number(ev.target.dataset.criterion);
      const c = this.criteria.find((x) => x.id === id);
      if (c) c.rating = ev.target.value;
    },

    get result() {
      let earned = 0, possible = 0, rated = 0, criticalFailed = false;
      for (const c of this.criteria) {
        if (!c.rating) continue;
        rated++;
        if (c.critical && c.rating === "N") criticalFailed = true;
        const f = { C: 1, P: 0.5, N: 0 }[c.rating];
        if (f === undefined) continue;
        possible += c.weight;
        earned += c.weight * f;
      }
      const score = possible ? Math.round((earned / possible) * 1000) / 10 : null;
      return { score, rated, criticalFailed, passed: score !== null && score >= 80 && !criticalFailed };
    },
    get scoreText() { return this.result.score === null ? "—" : this.result.score + "%"; },
    get ratedText() { return this.result.rated + " / " + this.total; },
    get isPass() { return this.result.score !== null && this.result.passed; },
    get isFail() { return this.result.score !== null && !this.result.passed; },
    get criticalFailed() { return this.result.criticalFailed; },
    get progressWidth() { return "width:" + Math.round((this.result.rated / Math.max(this.total, 1)) * 100) + "%"; },
    get onReview() { return this.step >= this.total; },
    get atStart() { return this.step === 0; },
    get stepText() {
      const en = document.documentElement.lang === "en";
      if (this.onReview) return en ? "Review and submit" : "المراجعة والإرسال";
      return en ? `Item ${this.step + 1} of ${this.total}` : `البند ${this.step + 1} من ${this.total}`;
    },

    next() { if (this.step < this.total) this.step++; },
    prev() { if (this.step > 0) this.step--; },
    goReview() { this.step = this.total; },
    goTo(ev) { this.step = Number(ev.currentTarget.dataset.step); },
  }));

  // Autosave feedback in the inspection header: "saving…", then "saved" (or
  // "kept on this phone" when offline), so the inspector knows every tap stuck.
  Alpine.data("saveState", () => ({
    state: "",
    init() {
      const mine = (e) => /^\/inspections\/\d+\/(items\/\d+|header)$/.test(((e.detail.pathInfo || {}).requestPath || (e.detail.requestConfig || {}).path || "").split("?")[0]);
      document.body.addEventListener("htmx:beforeRequest", (e) => { if (mine(e)) this.state = "saving"; });
      document.body.addEventListener("htmx:afterRequest", (e) => {
        if (!mine(e)) return;
        if (e.detail.successful) this.state = "saved";
        else if (!navigator.onLine) this.state = "queued";
        else this.state = "failed";
      });
      window.addEventListener("kq:queue", () => { if (window.kqQueue && window.kqQueue.count > 0) this.state = "queued"; });
    },
    get visible() { return this.state !== ""; },
    get saved() { return this.state === "saved"; },
    get tone() { return this.state === "failed" ? "text-fail" : this.state === "saved" ? "text-green" : "text-ink-80"; },
    get text() {
      const en = document.documentElement.lang === "en";
      const m = {
        saving: en ? "Saving…" : "جارٍ الحفظ…",
        saved: en ? "Saved" : "تم الحفظ",
        queued: en ? "Kept on this phone" : "محفوظ على الجوال",
        failed: en ? "Not saved — try again" : "لم يُحفظ — أعد المحاولة",
      };
      return m[this.state] || "";
    },
  }));

  // One criterion card inside the inspection flow; visible when it is the current step.
  Alpine.data("criterionCard", () => ({
    index: 0,
    init() { this.index = Number(this.$el.dataset.index); },
    get visible() { return this.step === this.index; },
  }));

  // Review panel visibility.
  Alpine.data("reviewPanel", () => ({
    get visible() { return this.onReview; },
  }));

  // ------------------------------------------------------------------ dates
  // Under a native date input, shows the chosen date as dd/mm/yyyy plus the
  // Umm al-Qura Hijri date (read-only). Native inputs display in the browser's
  // own locale format, so this line is the consistent reference.
  const hijriFmt = (() => {
    try {
      return new Intl.DateTimeFormat("en-u-ca-islamic-umalqura-nu-latn", { day: "2-digit", month: "2-digit", year: "numeric", timeZone: "UTC" });
    } catch (_) { return null; }
  })();
  // Gregorian dd/mm/yyyy in g, Umm al-Qura digits dd/mm/yyyy in h ("هـ" is in the markup).
  Alpine.data("dateEcho", () => ({
    g: "",
    h: "",
    init() {
      const input = this.$el.querySelector("input[type=date]");
      if (input) this.format(input.value);
    },
    echo(ev) { this.format(ev.target.value); },
    format(iso) {
      if (!iso) { this.g = ""; this.h = ""; return; }
      const [y, m, d] = iso.split("-");
      this.g = d + "/" + m + "/" + y;
      this.h = "";
      if (hijriFmt) {
        // formatToParts gives clean digits without bidi control marks.
        const parts = hijriFmt.formatToParts(new Date(Date.UTC(+y, +m - 1, +d, 12)));
        const get = (t) => (parts.find((p) => p.type === t) || {}).value || "";
        const hy = get("year").replace(/\D/g, "");
        if (hy) this.h = get("day") + "/" + get("month") + "/" + hy;
      }
    },
  }));

  // ------------------------------------------------------------------ generic helpers
  // Simple disclosure (menus, inline forms).
  Alpine.data("disclosure", () => ({
    open: false,
    init() { this.open = this.$el.dataset.open === "true"; },
    toggle() { this.open = !this.open; },
    close() { this.open = false; },
  }));

  // «أخرى» → a text box. Wrap a choice (select, radio or checkbox chips) and
  // its views.OtherInput in x-data="otherToggle" x-on:change="sync".
  Alpine.data("otherToggle", () => ({
    isOther: false, ready: false, root: null,
    init() { this.root = this.$el; this.sync(); this.ready = true; },
    sync() {
      let on = false;
      this.root.querySelectorAll("input[type=radio], input[type=checkbox]").forEach((i) => { if (i.value === "other" && i.checked) on = true; });
      this.root.querySelectorAll("select").forEach((s) => { if (s.value === "other") on = true; });
      const opened = on && !this.isOther && this.ready;
      this.isOther = on;
      if (opened) this.$nextTick(() => { const i = this.root.querySelector("[data-other-input]"); if (i) i.focus(); });
    },
  }));

  // A list that grows one row at a time: «＋» copies the <template
  // data-row-template> into [data-rows]; ✕ removes its own [data-row].
  // Rows are plain DOM (no x-for), so names stay in the server's order.
  Alpine.data("repeater", () => ({
    count: 0, max: 20, root: null,
    init() {
      this.root = this.$el; // in a click handler $el is the button, not the list
      this.max = Number(this.root.dataset.max || 20);
      this.recount();
      if (this.count === 0) this.add(null, false);
    },
    recount() { this.count = this.root.querySelectorAll("[data-rows] [data-row]").length; },
    add(e, focus) {
      if (this.count >= this.max) return;
      const tpl = this.root.querySelector("template[data-row-template]");
      const list = this.root.querySelector("[data-rows]");
      list.appendChild(tpl.content.cloneNode(true));
      this.recount();
      if (focus === false) return;
      const rows = list.querySelectorAll("[data-row]");
      const first = rows[rows.length - 1].querySelector("input, select, textarea");
      if (first) first.focus();
    },
    remove(e) {
      const row = e.target.closest("[data-row]");
      if (row) row.remove();
      this.recount();
      if (this.count === 0) this.add(null, false);
    },
    get full() { return this.count >= this.max; },
  }));

  // Filter panel: folded on phones unless filters are in use. The layout
  // itself is CSS (hidden md:grid, data-open=true → grid), so it never
  // depends on this script.
  Alpine.data("filterPanel", () => ({
    open: false,
    init() { this.open = this.$el.dataset.open === "true"; },
    toggle() { this.open = !this.open; },
  }));

  // Work order print page: opens the print dialog once fonts and images are
  // ready (data-auto="1"), and backs the toolbar's print button.
  Alpine.data("printPage", () => ({
    init() {
      if (this.$el.dataset.auto !== "1") return;
      const images = [...document.images].filter((i) => !i.complete)
        .map((i) => new Promise((ok) => { i.onload = i.onerror = ok; }));
      Promise.all([document.fonts.ready, ...images]).then(() => setTimeout(() => window.print(), 250));
    },
    print() { window.print(); },
  }));

  // ---------------------------------------------------------------- field work
  // Proof of presence: asks for the location once when an inspection opens,
  // stores it on the inspection, and keeps it for photos taken afterwards.
  Alpine.data("geoStamp", () => ({
    init() {
      if (!navigator.geolocation) return;
      navigator.geolocation.getCurrentPosition((pos) => {
        const c = pos.coords;
        window.__geo = { lat: c.latitude, lng: c.longitude, accuracy: Math.round(c.accuracy) };
        if (this.$el.dataset.done === "1") return;
        const body = new FormData();
        body.append("lat", c.latitude); body.append("lng", c.longitude); body.append("accuracy", Math.round(c.accuracy));
        fetch(this.$el.dataset.url, { method: "POST", body, credentials: "same-origin" }).catch(() => {});
      }, () => {}, { enableHighAccuracy: true, timeout: 15000, maximumAge: 60000 });
    },
  }));

  // ---------------------------------------------------------------- e-signatures
  // A signing pad: draw with a finger or mouse, type the name, or use the
  // saved signature. The PNG (cropped to the ink) goes
  // into the hidden "<prefix>_data" input and the method into "_method".
  // The server checks the image again (not blank, size) and seals it.
  // Every property is declared here: a property first set in a method would
  // land on the outermost component (Alpine's merged scope) and be shared.
  Alpine.data("signCapture", () => ({
    mode: "drawn", hasSaved: false, ink: false,
    root: null, pad: null, out: null, methodEl: null, nameEl: null,
    strokes: [], current: null, img: null, dpr: 1, cssW: 0, cssH: 0,
    init() {
      const ds = this.$el.dataset;
      this.hasSaved = ds.saved === "1";
      const modes = ["drawn", "typed"].concat(this.hasSaved ? ["saved"] : []);
      this.mode = modes.includes(ds.method) ? ds.method : (this.hasSaved ? "saved" : "drawn");
      // Direct references found inside this pad only ($refs isn't reliably
      // scoped while several pads initialise), kept for observers that may
      // fire after htmx swapped the pad out. In methods $el is the element
      // that fired the event, so the root is kept too.
      const root = this.root = this.$el;
      const ref = (n) => root.querySelector('[x-ref="' + n + '"]');
      const c = this.pad = ref("pad");
      this.out = ref("data"); this.methodEl = ref("method"); this.nameEl = ref("name");
      this.methodEl.value = this.mode;
      this.strokes = []; this.current = null; this.img = null; this.dpr = 1; this.cssW = 0; this.cssH = 0;
      const ro = new ResizeObserver(() => { if (!c.isConnected) { ro.disconnect(); return; } this.fit(); });
      ro.observe(c);
      // Shown again after a rejected form: keep what was signed.
      const prev = this.out.value;
      if (this.mode !== "saved" && prev.startsWith("data:image/png")) {
        const im = new Image();
        im.onload = () => { this.img = im; this.ink = true; this.redraw(); };
        im.src = prev;
      }
      const at = (e) => { const r = c.getBoundingClientRect(); return [e.clientX - r.left, e.clientY - r.top]; };
      c.addEventListener("pointerdown", (e) => {
        if (this.mode !== "drawn") return;
        e.preventDefault();
        c.setPointerCapture(e.pointerId);
        this.current = [at(e)];
        this.strokes.push(this.current);
        this.ink = true;
        this.redraw();
      });
      c.addEventListener("pointermove", (e) => {
        if (!this.current) return;
        this.current.push(at(e));
        this.redraw();
      });
      const end = () => { if (!this.current) return; this.current = null; this.export(); };
      c.addEventListener("pointerup", end);
      c.addEventListener("pointercancel", end);
    },
    get isDraw() { return this.mode === "drawn"; },
    get isType() { return this.mode === "typed"; },
    get isSaved() { return this.mode === "saved"; },
    get hintVisible() { return !this.ink && !this.isSaved; },
    get hint() {
      const el = this.root.querySelector("[data-draw]");
      if (!el) return "";
      return this.isType ? el.dataset.type : el.dataset.draw;
    },
    // Keep the drawing when the pad changes size (rotating a phone).
    fit() {
      const c = this.pad, r = c.getBoundingClientRect();
      if (!r.width || !r.height) return;
      const dpr = Math.min(window.devicePixelRatio || 1, 2);
      const w = Math.round(r.width * dpr), h = Math.round(r.height * dpr);
      if (c.width === w && c.height === h) return;
      if (this.cssW && this.cssW !== r.width) {
        const k = r.width / this.cssW, kh = r.height / this.cssH;
        for (const s of this.strokes) for (const p of s) { p[0] *= k; p[1] *= kh; }
      }
      c.width = w; c.height = h; this.dpr = dpr; this.cssW = r.width; this.cssH = r.height;
      if (this.isType) this.renderTyped(); else this.redraw();
    },
    pick(ev) {
      const m = ev.currentTarget.dataset.mode;
      if (m === this.mode) return;
      this.mode = m;
      this.methodEl.value = m;
      this.reset();
      if (m === "typed") this.renderTyped();
    },
    reset() {
      this.strokes = []; this.current = null; this.img = null; this.ink = false;
      this.out.value = "";
      this.redraw();
    },
    clear() { this.reset(); if (this.isType) this.renderTyped(); },
    undo() { this.strokes.pop(); this.ink = this.strokes.length > 0 || !!this.img; this.redraw(); this.export(); },
    nameChanged() { if (this.isType) this.renderTyped(); },
    signerName() {
      const n = this.nameEl ? this.nameEl.value : this.root.dataset.name;
      return String(n || "").replace(/\s+/g, " ").trim();
    },
    ctx2d() {
      const g = this.pad.getContext("2d", { willReadFrequently: true });
      g.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
      return g;
    },
    redraw() {
      const c = this.pad, g = this.ctx2d();
      g.clearRect(0, 0, c.width, c.height);
      if (this.img) {
        const k = Math.min(this.cssW / this.img.width, this.cssH / this.img.height, 1);
        const w = this.img.width * k, h = this.img.height * k;
        g.drawImage(this.img, (this.cssW - w) / 2, (this.cssH - h) / 2, w, h);
      }
      g.strokeStyle = "#4C4F53"; g.fillStyle = "#4C4F53"; g.lineWidth = 2.6; g.lineCap = "round"; g.lineJoin = "round";
      for (const s of this.strokes) {
        if (s.length === 1) { g.beginPath(); g.arc(s[0][0], s[0][1], 1.6, 0, Math.PI * 2); g.fill(); continue; }
        g.beginPath();
        s.forEach(([x, y], i) => (i ? g.lineTo(x, y) : g.moveTo(x, y)));
        g.stroke();
      }
    },
    // Typed: the signer's name in a handwriting style, fitted to the pad.
    renderTyped() {
      const c = this.pad, g = this.ctx2d(), text = this.signerName();
      g.clearRect(0, 0, c.width, c.height);
      this.ink = !!text;
      if (!text) { this.out.value = ""; return; }
      let size = Math.round(this.cssH * 0.5);
      const font = (px) => `italic 600 ${px}px "Avenir Next Arabic", "Segoe Script", "Brush Script MT", cursive`;
      g.font = font(size);
      while (size > 14 && g.measureText(text).width > this.cssW * 0.9) { size -= 2; g.font = font(size); }
      g.fillStyle = "#4C4F53"; g.textAlign = "center"; g.textBaseline = "middle";
      g.fillText(text, this.cssW / 2, this.cssH / 2);
      this.export();
    },
    // The PNG sent to the server: the ink only, with a small margin.
    export() {
      const out = this.out;
      if (this.isSaved || !this.ink) { out.value = ""; return; }
      const c = this.pad, g = c.getContext("2d", { willReadFrequently: true });
      const { data, width, height } = g.getImageData(0, 0, c.width, c.height);
      let x0 = width, y0 = height, x1 = -1, y1 = -1;
      for (let y = 0; y < height; y++) {
        for (let x = 0; x < width; x++) {
          if (data[(y * width + x) * 4 + 3] > 32) { if (x < x0) x0 = x; if (x > x1) x1 = x; if (y < y0) y0 = y; if (y > y1) y1 = y; }
        }
      }
      if (x1 < 0) { out.value = ""; return; }
      const pad = 12;
      x0 = Math.max(0, x0 - pad); y0 = Math.max(0, y0 - pad);
      x1 = Math.min(width - 1, x1 + pad); y1 = Math.min(height - 1, y1 + pad);
      const w = x1 - x0 + 1, h = y1 - y0 + 1;
      const k = Math.min(1, 1200 / w, 600 / h);
      const t = document.createElement("canvas");
      t.width = Math.max(40, Math.round(w * k)); t.height = Math.max(20, Math.round(h * k));
      t.getContext("2d", { willReadFrequently: true }).drawImage(c, x0, y0, w, h, (t.width - w * k) / 2, (t.height - h * k) / 2, w * k, h * k);
      out.value = t.toDataURL("image/png");
    },
  }));

  // The signer's location as optional evidence on a signing form: reuses the
  // fix the inspection page already took, otherwise asks once.
  Alpine.data("geoFill", () => ({
    init() {
      const root = this.$el, ref = (n) => root.querySelector('[x-ref="' + n + '"]');
      const set = (g) => { ref("lat").value = g.lat; ref("lng").value = g.lng; ref("acc").value = g.accuracy; };
      if (window.__geo) { set(window.__geo); return; }
      if (!navigator.geolocation) return;
      navigator.geolocation.getCurrentPosition((pos) => {
        const c = pos.coords;
        window.__geo = { lat: c.latitude, lng: c.longitude, accuracy: Math.round(c.accuracy) };
        set(window.__geo);
      }, () => {}, { enableHighAccuracy: true, timeout: 15000, maximumAge: 60000 });
    },
  }));

  // How the contractor's representative signs: now / later from the portal / absent.
  Alpine.data("repChoice", () => ({
    choice: "now",
    init() {
      const on = this.$el.querySelector('input[name="rep_choice"]:checked');
      this.choice = on ? on.value : (this.$el.dataset.choice || "now");
    },
    pick(ev) { this.choice = ev.target.value; },
    get isNow() { return this.choice === "now"; },
    get isAbsent() { return this.choice === "absent"; },
  }));

  // ---------------------------------------------------------------- maps
  // A small read-only map of GPS fixes with their accuracy circle.
  Alpine.data("locationView", () => ({
    root: null,
    init() {
      this.root = this.$el;
      if (!window.L) return;
      let ms = [];
      try { ms = JSON.parse(this.$el.dataset.markers || "[]"); } catch { ms = []; }
      if (!ms.length) return;
      const el = this.$el;
      const ro = new ResizeObserver(() => {
        if (!el.isConnected) { ro.disconnect(); return; }
        if (!lf(this.root).map && el.offsetWidth) this.build(ms);
        else if (lf(this.root).map) lf(this.root).map.invalidateSize();
      });
      ro.observe(el);
    },
    build(ms) {
      lf(this.root).map = L.map(this.root, { scrollWheelZoom: false, dragging: !L.Browser.mobile, tap: false });
      lf(this.root).map.attributionControl.setPrefix(false);
      osmTiles(this.root.dataset.attribution, () => {}).addTo(lf(this.root).map);
      const pts = [];
      for (const m of ms) {
        const ll = [m.lat, m.lng];
        pts.push(ll);
        if (m.accuracy > 0) L.circle(ll, { radius: m.accuracy, color: "#93BBCA", weight: 1, fillOpacity: 0.15 }).addTo(lf(this.root).map);
        L.circleMarker(ll, { radius: 7, color: "#ffffff", weight: 2, fillColor: "#93BBCA", fillOpacity: 1 }).bindTooltip(m.label).addTo(lf(this.root).map);
      }
      if (pts.length > 1) lf(this.root).map.fitBounds(pts, { padding: [30, 30], maxZoom: 18 });
      else lf(this.root).map.setView(pts[0], 17);
    },
  }));

  // Copy a value (coordinates) to the clipboard.
  Alpine.data("copyText", () => ({
    label: "", orig: "",
    init() { this.orig = this.$el.textContent.trim(); this.label = this.orig; },
    copy() {
      const text = this.$el.dataset.text;
      const done = () => { this.label = this.$el.dataset.done; setTimeout(() => { this.label = this.orig; }, 1500); };
      if (navigator.clipboard && window.isSecureContext) {
        navigator.clipboard.writeText(text).then(done).catch(() => {});
        return;
      }
      const ta = document.createElement("textarea");
      ta.value = text; ta.setAttribute("readonly", ""); ta.style.position = "fixed"; ta.style.opacity = "0";
      document.body.appendChild(ta); ta.select();
      try { document.execCommand("copy"); done(); } catch { /* nothing to do */ }
      ta.remove();
    },
  }));

  // Draw on a photo (circles, arrows) and save the drawn copy; the original stays.
  Alpine.data("photoAnnotate", () => ({
    saving: false, error: false, strokes: [],
    init() {
      const c = this.$refs.canvas;
      this.img = new Image();
      this.img.onload = () => { c.width = this.img.naturalWidth; c.height = this.img.naturalHeight; this.redraw(); };
      this.img.src = this.$el.dataset.src;
      const at = (e) => { const r = c.getBoundingClientRect(); return [(e.clientX - r.left) * c.width / r.width, (e.clientY - r.top) * c.height / r.height]; };
      let cur = null;
      c.addEventListener("pointerdown", (e) => { c.setPointerCapture(e.pointerId); cur = [at(e)]; this.strokes.push(cur); });
      c.addEventListener("pointermove", (e) => { if (!cur) return; cur.push(at(e)); this.redraw(); });
      c.addEventListener("pointerup", () => { cur = null; });
    },
    redraw() {
      const c = this.$refs.canvas, g = c.getContext("2d");
      g.drawImage(this.img, 0, 0);
      g.strokeStyle = "#A65A4E"; g.lineWidth = Math.max(4, c.width / 150); g.lineCap = "round"; g.lineJoin = "round";
      for (const s of this.strokes) { g.beginPath(); s.forEach(([x, y], i) => (i ? g.lineTo(x, y) : g.moveTo(x, y))); g.stroke(); }
    },
    undo() { this.strokes.pop(); this.redraw(); },
    save() {
      this.saving = true; this.error = false;
      this.$refs.canvas.toBlob((blob) => {
        const body = new FormData();
        body.append("image", blob, "annotated.jpg");
        fetch(this.$el.dataset.url, { method: "POST", body, credentials: "same-origin" })
          .then((r) => { if (!r.ok) throw new Error(r.status); window.location.href = this.$el.dataset.back; })
          .catch(() => { this.error = true; this.saving = false; });
      }, "image/jpeg", 0.88);
    },
  }));

  // Offline: banner with the number of saves waiting, and the submit guard.
  Alpine.data("offlineStatus", () => ({
    pending: 0, online: navigator.onLine,
    init() {
      const sync = () => { this.pending = window.kqQueue ? window.kqQueue.count : 0; this.online = navigator.onLine; };
      window.addEventListener("kq:queue", sync); window.addEventListener("online", sync); window.addEventListener("offline", sync);
      sync();
    },
    get visible() { return !this.online || this.pending > 0; },
    get text() {
      const en = document.documentElement.lang === "en";
      if (!this.online) return en ? `Offline — saves are kept on this phone and sent when the connection returns (${this.pending})` : `غير متصل — تُحفظ التعديلات على الجوال وتُرسل عند عودة الاتصال (${this.pending})`;
      return en ? `Sending saved changes… (${this.pending})` : `جارٍ إرسال التعديلات المحفوظة… (${this.pending})`;
    },
  }));
  Alpine.data("offlineGuard", () => ({
    pending: 0, online: navigator.onLine,
    init() {
      const sync = () => { this.pending = window.kqQueue ? window.kqQueue.count : 0; this.online = navigator.onLine; };
      window.addEventListener("kq:queue", sync); window.addEventListener("online", sync); window.addEventListener("offline", sync);
      sync();
    },
    get blocked() { return !this.online || this.pending > 0; },
    get blockedText() {
      return document.documentElement.lang === "en"
        ? "Submit is available once you're online and every change has been sent."
        : "يتاح الإرسال عند عودة الاتصال وإرسال كل التعديلات المحفوظة.";
    },
  }));

  // Live "total of 100" for weight inputs ([data-weight]) inside the
  // component; the messages come from the weightTotal template's data-*.
  Alpine.data("weightTotal", () => ({
    total: 0,
    init() { this.recount(); },
    recount() {
      let sum = 0;
      this.$root.querySelectorAll("[data-weight]").forEach((el) => {
        const n = parseInt(toASCII(el.value), 10);
        if (!isNaN(n)) sum += n;
      });
      this.total = sum;
    },
    msg(kind) {
      const el = this.$root.querySelector("[data-ok]");
      return el ? el.dataset[kind] : "";
    },
    get totalText() {
      const gap = 100 - this.total;
      if (gap === 0) return this.msg("ok");
      return this.msg(gap > 0 ? "under" : "over").replace("{sum}", this.total).replace("{gap}", Math.abs(gap));
    },
    get totalClass() { return this.total === 100 ? "text-green" : "text-fail"; },
  }));

  // Confirmation step built into the page (no window.confirm in the flow).
  // Live time since the contractor was told (فرضية clock card): m:ss, then h:mm:ss.
  Alpine.data("elapsed", () => ({
    text: "",
    timer: null,
    init() {
      const since = Number(this.$el.dataset.since);
      const tick = () => {
        const s = Math.max(0, Math.floor((Date.now() - since) / 1000));
        const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), sec = String(s % 60).padStart(2, "0");
        this.text = h > 0 ? h + ":" + String(m).padStart(2, "0") + ":" + sec : m + ":" + sec;
      };
      tick();
      this.timer = setInterval(tick, 1000);
    },
    destroy() { clearInterval(this.timer); },
  }));

  // Drill time editor: the report's day and clock time, then the response
  // and repair durations as h:mm with ± buttons; shows the total live.
  // Live weighted score while filling a فرضية: «تم» full weight, «تم جزئياً»
  // half, «لا ينطبق» left out (as domain.DrillScoreWeighted).
  Alpine.data("drillLiveScore", () => ({
    text: "—",
    cls: "",
    left: "",
    init() {
      this.root = this.$el;
      this.recalc();
    },
    recalc() {
      const credit = { pass: 1, partial: 0.5, fail: 0 };
      let got = 0, total = 0, open = 0, msg = "";
      this.root.querySelectorAll(".drill-crit").forEach((c) => {
        const w = parseFloat(c.dataset.weight || "0");
        msg = c.dataset.leftMsg || msg;
        const on = c.querySelector('input[name="result"]:checked');
        if (!on) { open++; return; }
        if (!(on.value in credit) || w <= 0) return;
        got += w * credit[on.value];
        total += w;
      });
      const mark = parseFloat(this.root.dataset.passMark || "70");
      if (total === 0) { this.text = "—"; this.cls = ""; }
      else {
        const v = Math.round((got / total) * 10000) / 100;
        this.text = v + "%";
        this.cls = v >= mark ? "text-green" : "text-fail";
      }
      this.left = open > 0 ? msg.replace("%d", open) : "";
    },
  }));

  // Scenario editor: one card per معيار; the weights must add up to 100.
  Alpine.data("criteriaEditor", () => ({
    total: "0",
    ok: false,
    init() {
      this.root = this.$el;
      this.list = this.root.querySelector("[data-cards]");
      this.tpl = this.root.querySelector("template[data-card-template]");
      this.recalc();
    },
    cards() {
      return Array.from(this.list.querySelectorAll("[data-card]"));
    },
    num(v) {
      v = String(v || "").replace(/[٠-٩]/g, (d) => "٠١٢٣٤٥٦٧٨٩".indexOf(d)).replace("\u066b", ".");
      const n = parseFloat(v);
      return isNaN(n) ? 0 : n;
    },
    recalc() {
      let sum = 0;
      this.cards().forEach((c, i) => {
        c.querySelector("[data-num]").textContent = i + 1;
        sum += this.num(c.querySelector('[name="crit_weight"]').value);
      });
      sum = Math.round(sum * 100) / 100;
      this.total = String(sum);
      this.ok = Math.abs(sum - 100) <= 0.05;
    },
    add() {
      const node = this.tpl.content.firstElementChild.cloneNode(true);
      this.list.appendChild(node);
      node.querySelector('[name="crit_label"]').focus();
      this.recalc();
    },
    card(e) {
      return e.target.closest("[data-card]");
    },
    up(e) {
      const c = this.card(e), p = c.previousElementSibling;
      if (p) this.list.insertBefore(c, p);
      this.recalc();
    },
    down(e) {
      const c = this.card(e), n = c.nextElementSibling;
      if (n) this.list.insertBefore(n, c);
      this.recalc();
    },
    remove(e) {
      const c = this.card(e);
      if (this.cards().length > 1) c.remove();
      else c.querySelectorAll("input, textarea").forEach((i) => (i.value = ""));
      this.recalc();
    },
    even() {
      const cs = this.cards(), n = cs.length;
      const each = Math.floor(10000 / n) / 100;
      cs.forEach((c, i) => {
        const w = i === n - 1 ? Math.round((100 - each * (n - 1)) * 100) / 100 : each;
        c.querySelector('[name="crit_weight"]').value = String(w);
      });
      this.recalc();
    },
  }));

  Alpine.data("drillTimeEditor", () => ({
    total: "—", root: null,
    init() { this.root = this.$el; this.recalc(); },
    parse(v) {
      v = String(v || "").trim().replace(/[٠-٩]/g, (d) => "٠١٢٣٤٥٦٧٨٩".indexOf(d));
      if (!v) return null;
      const m = v.match(/^(\d{1,2}):(\d{2})$/) || v.match(/^()(\d{1,4})$/);
      if (!m) return null;
      return Number(m[1] || 0) * 60 + Number(m[2]);
    },
    fmt(min) { return Math.floor(min / 60) + ":" + String(min % 60).padStart(2, "0"); },
    field(name) { return this.root.querySelector('[name="' + name + '"]'); },
    bump(ev) {
      const b = ev.currentTarget, f = this.field(b.dataset.target);
      if (!f) return;
      const cur = this.parse(f.value) || 0;
      f.value = this.fmt(Math.max(0, cur + Number(b.dataset.step)));
      this.recalc();
    },
    setDay(ev) {
      const f = this.root.querySelector("[data-day-input]");
      if (f) f.value = ev.currentTarget.dataset.day;
    },
    recalc() {
      const r = this.field("response"), p = this.field("repair");
      const a = r ? this.parse(r.value) : null, b = p ? this.parse(p.value) : null;
      this.total = a === null ? "—" : this.fmt(a + (b || 0));
    },
  }));

  // Reads an asset tag's QR code or barcode with the camera into the field:
  // the browser's BarcodeDetector where there is one, else the bundled jsQR
  // (loaded on first use). A link gives its id parameter or last segment.
  Alpine.data("qrScan", () => ({
    open: false, error: "", stream: null, timer: null, root: null,
    init() { this.root = this.$el; },
    msg(k) { const m = this.root.querySelector("[data-msg-nocam]"); return m ? m.dataset[k] : ""; },
    tag(raw) {
      let s = String(raw || "").trim().replace(/[٠-٩]/g, (d) => "٠١٢٣٤٥٦٧٨٩".indexOf(d));
      try {
        const u = new URL(s);
        for (const k of ["asset", "assetnum", "tag", "id", "code"]) { const v = u.searchParams.get(k); if (v) return v.trim().slice(0, 40); }
        const parts = u.pathname.split("/").filter(Boolean);
        return parts.length ? parts[parts.length - 1].slice(0, 40) : "";
      } catch (_) { /* not a link */ }
      return s.split(/[\r\n]/)[0].trim().slice(0, 40);
    },
    loadJsQR() {
      if (window.jsQR) return Promise.resolve(window.jsQR);
      return new Promise((ok, fail) => {
        const sc = document.createElement("script");
        sc.src = "/static/vendor/jsqr/jsQR.js";
        sc.onload = () => (window.jsQR ? ok(window.jsQR) : fail());
        sc.onerror = fail;
        document.head.appendChild(sc);
      });
    },
    async start() {
      this.error = "";
      if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) { this.error = this.msg("msgUnsupported"); this.open = true; return; }
      this.open = true;
      try {
        this.stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: "environment" } });
      } catch (_) { this.error = this.msg("msgNocam"); return; }
      const video = this.$refs.video;
      video.srcObject = this.stream;
      await video.play().catch(() => {});
      let detect;
      if ("BarcodeDetector" in window) {
        const bd = new window.BarcodeDetector();
        detect = async () => { const r = await bd.detect(video); return r.length ? r[0].rawValue : null; };
      } else {
        let jsQR;
        try { jsQR = await this.loadJsQR(); } catch (_) { this.error = this.msg("msgUnsupported"); return; }
        const c = document.createElement("canvas"), g = c.getContext("2d", { willReadFrequently: true });
        detect = async () => {
          if (!video.videoWidth) return null;
          c.width = video.videoWidth; c.height = video.videoHeight;
          g.drawImage(video, 0, 0);
          const r = jsQR(g.getImageData(0, 0, c.width, c.height).data, c.width, c.height);
          return r ? r.data : null;
        };
      }
      const loop = async () => {
        if (!this.open) return;
        let v = null;
        try { v = await detect(); } catch (_) { /* next frame */ }
        if (v) {
          const f = this.$refs.field;
          f.value = this.tag(v);
          f.dispatchEvent(new Event("change", { bubbles: true }));
          this.stop();
          return;
        }
        this.timer = setTimeout(loop, 250);
      };
      loop();
    },
    stop() {
      this.open = false;
      clearTimeout(this.timer);
      if (this.stream) { this.stream.getTracks().forEach((t) => t.stop()); this.stream = null; }
    },
    destroy() { this.stop(); },
  }));

  Alpine.data("confirmAction", () => ({
    asking: false,
    ask() { this.asking = true; },
    cancel() { this.asking = false; },
  }));

  // Client-side search over a list's rows (tr[data-search]), e.g. users.
  Alpine.data("rowFilter", () => ({
    hidden: 0, shown: 0,
    filter(e) {
      const q = e.target.value.trim().toLowerCase();
      let hidden = 0, shown = 0;
      this.$root.querySelectorAll("[data-search]").forEach((r) => {
        const hit = !q || r.dataset.search.toLowerCase().includes(q);
        r.hidden = !hit;
        if (hit) shown++; else hidden++;
      });
      this.hidden = hidden; this.shown = shown;
    },
    get shownText() { return document.documentElement.lang === "en" ? `${this.shown} shown` : `المعروض: ${this.shown}`; },
  }));

  // ------------------------------------------------------------------ safety incidents
  // Report form: shows the near-miss or LTA section for the chosen kind (and
  // the injured person only when the LTA hurt someone) and previews the
  // near-miss risk (same 3×3 matrix as domain.IncidentRisk).
  // data-risk-labels holds {low, medium, high} in the page language.
  Alpine.data("incidentForm", () => ({
    kind: "", injury: "", severity: "", likelihood: "", labels: {},
    init() {
      const d = this.$el.dataset;
      this.kind = d.kind || ""; this.injury = d.injury || ""; this.severity = d.severity || ""; this.likelihood = d.likelihood || "";
      try { this.labels = JSON.parse(d.riskLabels || "{}"); } catch { this.labels = {}; }
    },
    pickKind(e) { this.kind = e.target.value; },
    pickInjury(e) { this.injury = e.target.value; },
    get injured() { return this.injury === "yes"; },
    pickSeverity(e) { this.severity = e.target.value; },
    pickLikelihood(e) { this.likelihood = e.target.value; },
    get chosen() { return this.kind !== ""; },
    get isNearMiss() { return this.kind === "near_miss"; },
    get isLTA() { return this.kind === "lta"; },
    get risk() {
      const s = ["minor", "serious", "major"].indexOf(this.severity) + 1;
      const l = ["unlikely", "possible", "likely"].indexOf(this.likelihood) + 1;
      if (!s || !l) return "";
      const n = s * l;
      return n >= 6 ? "high" : n >= 3 ? "medium" : "low";
    },
    get riskText() { return this.labels[this.risk] || ""; },
    get riskHigh() { return this.risk === "high"; },
    get riskMedium() { return this.risk === "medium"; },
    get riskLow() { return this.risk === "low"; },
  }));

  // "Did anything happen?" in the inspection review: the report form needs a
  // connection, so offline the link is replaced by a short explanation.
  Alpine.data("incidentGate", () => ({
    online: navigator.onLine, open: false,
    init() {
      const sync = () => { this.online = navigator.onLine; };
      window.addEventListener("online", sync); window.addEventListener("offline", sync);
    },
    yes() { this.open = true; },
    no() { this.open = false; },
    get offline() { return !this.online; },
  }));
});

// Arabic-Indic and Persian digits → 0-9 (numbers typed on an Arabic keyboard).
function toASCII(v) {
  return String(v || "").replace(/[٠-٩]/g, (d) => d.charCodeAt(0) - 0x660).replace(/[۰-۹]/g, (d) => d.charCodeAt(0) - 0x6f0);
}
// ------------------------------------------------------------------ map helpers
// Leaflet objects live outside Alpine's reactive state: proxies around a map
// break Leaflet (zoom animations, layer removal). One record per component root.
const lfState = new WeakMap();
function lf(el) {
  let s = lfState.get(el);
  if (!s) { s = {}; lfState.set(el, s); }
  return s;
}

// OpenStreetMap tiles. The tile servers need a Referer, so tiles send the
// origin (never the page path). onFail(true) when no tile could load.
function osmTiles(attribution, onFail) {
  const layer = L.tileLayer("https://tile.openstreetmap.org/{z}/{x}/{y}.png", {
    maxZoom: 19, attribution: attribution || "© OpenStreetMap", referrerPolicy: "strict-origin-when-cross-origin",
  });
  let loaded = false, errors = 0;
  layer.on("tileload", () => { loaded = true; onFail(false); });
  layer.on("tileerror", () => { errors++; if (!loaded && errors >= 4) onFail(true); });
  return layer;
}

function message(key) { const t = document.getElementById("toast"); return (t && t.dataset[key]) || ""; }
function showToast(text, tone) {
  if (!text) return;
  document.body.dispatchEvent(new CustomEvent("toast", { detail: { message: text, tone } }));
}

// ------------------------------------------------------------------ smaller photos
// Phone photos are several MB; over weak site signal (and in the offline
// queue) that is slow and wasteful. Each chosen photo is redrawn at most
// 1600 px on its longest side as a JPEG before it is sent. Time and place
// travel as separate fields, so the dropped EXIF is no loss. A photo that
// can't be decoded here goes as it is and the server still checks it.
const PHOTO_MAX_SIDE = 1600, PHOTO_KEEP_BYTES = 500 * 1024;
async function shrinkPhoto(file) {
  if (!file.type.startsWith("image/") || file.size <= PHOTO_KEEP_BYTES || file.type === "image/gif") return file;
  try {
    const bmp = await createImageBitmap(file, { imageOrientation: "from-image" });
    const scale = Math.min(1, PHOTO_MAX_SIDE / Math.max(bmp.width, bmp.height));
    const c = document.createElement("canvas");
    c.width = Math.round(bmp.width * scale); c.height = Math.round(bmp.height * scale);
    c.getContext("2d").drawImage(bmp, 0, 0, c.width, c.height);
    bmp.close();
    const blob = await new Promise((ok) => c.toBlob(ok, "image/jpeg", 0.8));
    if (!blob || blob.size >= file.size) return file;
    return new File([blob], file.name.replace(/\.[^.]*$/, "") + ".jpg", { type: "image/jpeg", lastModified: file.lastModified });
  } catch { return file; }
}
document.addEventListener("change", async (e) => {
  const input = e.target;
  if (!(input instanceof HTMLInputElement) || input.type !== "file" || !(input.accept || "").startsWith("image")) return;
  const form = input.form;
  if (input.files.length) {
    if (form) form.dataset.resizing = "1";
    try {
      const out = new DataTransfer();
      for (const f of await Promise.all([...input.files].map(shrinkPhoto))) out.items.add(f);
      input.files = out.files;
    } catch { /* keep the originals */ }
    if (form) delete form.dataset.resizing;
  }
  if (form) form.dispatchEvent(new Event("kq:ready", { bubbles: true })); // htmx photo forms send on this
  const held = form && form.__heldSubmit;
  if (held) { form.__heldSubmit = null; form.requestSubmit(held === true ? undefined : held); }
});
// A form sent while its photos are still being shrunk waits for them.
document.addEventListener("submit", (e) => {
  const f = e.target;
  if (!f.dataset.resizing) return;
  e.preventDefault(); e.stopImmediatePropagation();
  f.__heldSubmit = e.submitter || true;
}, true);

// ------------------------------------------------------------------ everyday safety nets
// 1. A form can't be sent twice by tapping again on a slow connection.
document.addEventListener("submit", (e) => {
  const f = e.target;
  // Attributes, not f.method / f.target: an input named "method" or "target"
  // would shadow those properties.
  if (e.defaultPrevented || (f.getAttribute("method") || "get").toLowerCase() !== "post" || f.getAttribute("target") === "_blank" || f.hasAttribute("hx-post")) return;
  delete f.dataset.dirty;
  setTimeout(() => { // after the browser has read the clicked button's value
    f.querySelectorAll("button[type=submit], button:not([type])").forEach((b) => {
      b.disabled = true; b.dataset.label = b.textContent; b.textContent = message("saving") || b.textContent;
    });
  }, 0);
  setTimeout(() => restoreButtons(f), 15000); // e.g. a download that keeps the page
});
function restoreButtons(root) {
  root.querySelectorAll("button[data-label]").forEach((b) => { b.disabled = false; b.textContent = b.dataset.label; delete b.dataset.label; });
}
window.addEventListener("pageshow", () => restoreButtons(document)); // back button

// 2. Leaving a form with unsaved typing asks first (forms marked data-guard).
document.addEventListener("input", (e) => {
  const f = e.target.form;
  if (f && f.hasAttribute("data-guard")) f.dataset.dirty = "1";
});
window.addEventListener("beforeunload", (e) => {
  if (document.querySelector("form[data-dirty]")) { e.preventDefault(); e.returnValue = message("unsaved"); }
});

// 3. After a rejected form, bring the first problem into view.
function focusFirstError(root) {
  const el = (root || document).querySelector("[aria-invalid=true], [data-errors]");
  if (!el) return;
  el.scrollIntoView({ block: "center", behavior: "smooth" });
  if (el.matches("input, select, textarea")) el.focus({ preventScroll: true });
}
document.addEventListener("DOMContentLoaded", () => focusFirstError());

// ------------------------------------------------------------------ htmx glue
// Show a toast when the server sends an HX-Trigger: {"toast": {"message": "...", "tone": "ok"}}
document.body.addEventListener("toast", (e) => {
  const el = document.getElementById("toast");
  if (!el) return;
  const { message, tone } = e.detail || {};
  el.textContent = message || "";
  el.dataset.tone = tone || "";
  el.hidden = false;
  clearTimeout(el._t);
  el._t = setTimeout(() => { el.hidden = true; }, 3500);
});

// Treat 422 responses as swappable (validation errors re-render the form).
document.body.addEventListener("htmx:beforeSwap", (e) => {
  if (e.detail.xhr.status === 422) {
    e.detail.shouldSwap = true;
    e.detail.isError = false;
  }
});
document.body.addEventListener("htmx:afterSwap", (e) => {
  if (e.detail.xhr && e.detail.xhr.status === 422) focusFirstError(e.detail.target);
});
// A background save that failed must never look like it worked.
document.body.addEventListener("htmx:responseError", (e) => {
  const st = e.detail.xhr.status;
  if (st === 422) return;
  showToast(message(st === 401 || st === 403 ? "expired" : "serverError"), "warn");
});

// ------------------------------------------------------------------ offline queue
// Inspection saves (ratings, notes, photos) that fail for lack of a
// connection are kept in IndexedDB and replayed in order when it returns.
(() => {
  const DB = "kidana-queue", STORE = "requests";
  const open = () => new Promise((ok, fail) => {
    const req = indexedDB.open(DB, 1);
    req.onupgradeneeded = () => req.result.createObjectStore(STORE, { keyPath: "id", autoIncrement: true });
    req.onsuccess = () => ok(req.result); req.onerror = () => fail(req.error);
  });
  const tx = async (mode, fn) => { const db = await open(); return new Promise((ok, fail) => {
    const t = db.transaction(STORE, mode); const r = fn(t.objectStore(STORE)); t.oncomplete = () => ok(r && r.result); t.onerror = () => fail(t.error);
  }); };
  const queue = window.kqQueue = { count: 0 };
  const announce = async () => { queue.count = await tx("readonly", (s) => s.count()) || 0; window.dispatchEvent(new Event("kq:queue")); };
  const queueable = (path) =>
    /^\/inspections\/\d+\/(items\/\d+|header|photos)$/.test(path) || /^\/drills\/\d+\/(times|results\/\d+|details|photos)$/.test(path);

  queue.add = async (path, form) => {
    const entries = [];
    for (const [k, v] of form.entries()) entries.push([k, v]); // File/Blob values store natively
    await tx("readwrite", (s) => s.add({ path, entries, at: Date.now() }));
    announce();
  };
  let replaying = false;
  queue.replay = async () => {
    if (replaying || !navigator.onLine) return;
    replaying = true;
    try {
      const all = await tx("readonly", (s) => s.getAll()) || [];
      for (const item of all) {
        const body = new FormData();
        for (const [k, v] of item.entries) body.append(k, v);
        let res;
        try { res = await fetch(item.path, { method: "POST", body, credentials: "same-origin" }); } catch { break; } // still offline
        if (res.ok || (res.status >= 400 && res.status < 500)) await tx("readwrite", (s) => s.delete(item.id)); // 4xx: drop, it can never succeed
        else break;
      }
    } finally { replaying = false; announce(); }
  };

  // Catch htmx saves that never reached the server.
  document.body.addEventListener("htmx:sendError", (e) => {
    const cfg = e.detail.requestConfig || {};
    if (cfg.verb !== "post" || !queueable(cfg.path)) { showToast(message("offline"), "warn"); return; }
    const form = cfg.formData instanceof FormData ? cfg.formData : new FormData(e.detail.elt.closest("form") || undefined);
    queue.add(cfg.path, form);
  });
  // A فرضية time stamp carries the moment of the tap, so one saved offline
  // keeps the real time.
  document.body.addEventListener("htmx:configRequest", (e) => {
    if (/^\/drills\/\d+\/times$/.test(e.detail.path)) e.detail.parameters.now_ms = String(Date.now());
  });
  // Photos carry the location and device time when known.
  document.body.addEventListener("htmx:configRequest", (e) => {
    if (!/\/photos$/.test(e.detail.path)) return;
    const p = e.detail.parameters;
    p.captured_at = String(Date.now());
    if (window.__geo) { p.lat = window.__geo.lat; p.lng = window.__geo.lng; p.accuracy = window.__geo.accuracy; }
  });
  window.addEventListener("online", () => queue.replay());
  setInterval(() => queue.replay(), 20000);
  announce().then(() => queue.replay());

  // Installable app + offline pages.
  if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js").catch(() => {});
  // Signing out clears pages kept for offline use on this device.
  document.addEventListener("submit", (e) => {
    if (e.target.matches('form[action="/logout"]') && window.caches) caches.keys().then((ks) => ks.forEach((k) => caches.delete(k)));
  });
})();

// Error summaries list problems in the order their fields appear on the
// page (the server only knows field names, not the layout).
function orderErrorSummaries(root) {
  (root || document).querySelectorAll("[data-error-summary]").forEach((ul) => {
    const pos = (li) => {
      const id = (li.querySelector("a") || {}).hash || "";
      const el = id && document.getElementById(id.slice(1));
      return el ? el : null;
    };
    const items = [...ul.children];
    items.sort((a, b) => {
      const ea = pos(a), eb = pos(b);
      if (!ea || !eb) return ea ? -1 : eb ? 1 : 0;
      return ea.compareDocumentPosition(eb) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1;
    });
    items.forEach((li) => ul.appendChild(li));
  });
}
document.addEventListener("DOMContentLoaded", () => orderErrorSummaries());
document.body && document.body.addEventListener("htmx:afterSwap", (e) => orderErrorSummaries(e.target));
