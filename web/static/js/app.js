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

  // Row selection for bulk actions in a list: checkboxes carry
  // x-on:change="recount", the header box x-on:change="toggleAll".
  Alpine.data("bulkSelect", () => ({
    count: 0,
    boxes() { return [...this.$root.querySelectorAll('input[name="ids"]')]; },
    recount() { this.count = this.boxes().filter((b) => b.checked).length; },
    toggleAll(ev) { for (const b of this.boxes()) b.checked = ev.target.checked; this.recount(); },
    get selectedText() { return (document.documentElement.lang === "en" ? "Selected: " : "المحدد: ") + this.count; },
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
  // A signing pad: draw with a finger or mouse, type the name, upload an
  // image, or use the saved signature. The PNG (cropped to the ink) goes
  // into the hidden "<prefix>_data" input and the method into "_method".
  // The server checks the image again (not blank, size) and seals it.
  // Every property is declared here: a property first set in a method would
  // land on the outermost component (Alpine's merged scope) and be shared.
  Alpine.data("signCapture", () => ({
    mode: "drawn", hasSaved: false, ink: false, uploadError: false,
    root: null, pad: null, out: null, methodEl: null, nameEl: null,
    strokes: [], current: null, img: null, dpr: 1, cssW: 0, cssH: 0,
    init() {
      const ds = this.$el.dataset;
      this.hasSaved = ds.saved === "1";
      const modes = ["drawn", "typed", "uploaded"].concat(this.hasSaved ? ["saved"] : []);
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
    get isUpload() { return this.mode === "uploaded"; },
    get isSaved() { return this.mode === "saved"; },
    get hintVisible() { return !this.ink && !this.isSaved; },
    get hint() {
      const el = this.root.querySelector("[data-draw]");
      if (!el) return "";
      return this.isType ? el.dataset.type : this.isUpload ? el.dataset.upload : el.dataset.draw;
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
      this.strokes = []; this.current = null; this.img = null; this.ink = false; this.uploadError = false;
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
    // Upload: scale the image into the pad and make the paper transparent.
    upload(ev) {
      const file = ev.target.files && ev.target.files[0];
      ev.target.value = "";
      this.uploadError = false;
      if (!file) return;
      if (!/^image\/(png|jpeg|webp)$/.test(file.type) || file.size > 10 * 1024 * 1024) { this.uploadError = true; return; }
      const url = URL.createObjectURL(file);
      const im = new Image();
      im.onload = () => {
        URL.revokeObjectURL(url);
        const k = Math.min(1200 / im.width, 600 / im.height, 1);
        const w = Math.max(1, Math.round(im.width * k)), h = Math.max(1, Math.round(im.height * k));
        const off = document.createElement("canvas");
        off.width = w; off.height = h;
        const og = off.getContext("2d", { willReadFrequently: true });
        og.drawImage(im, 0, 0, w, h);
        const d = og.getImageData(0, 0, w, h), px = d.data;
        let dark = 0;
        for (let i = 0; i < px.length; i += 4) {
          const lum = 0.299 * px[i] + 0.587 * px[i + 1] + 0.114 * px[i + 2];
          if (lum > 190) px[i + 3] = 0; else { px[i + 3] = 255; dark++; }
        }
        if (dark < 150) { this.uploadError = true; return; }
        og.putImageData(d, 0, 0);
        this.strokes = []; this.img = off; this.ink = true;
        this.redraw(); this.export();
      };
      im.onerror = () => { URL.revokeObjectURL(url); this.uploadError = true; };
      im.src = url;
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
  // Pick a location on an OpenStreetMap map or type latitude/longitude;
  // each follows the other. Pasted Google Maps links and degrees-minutes-
  // seconds are understood (mirrors domain.ParseLatLng on the server).
  Alpine.data("locationPicker", () => ({
    hasPin: false, mapFailed: false, locating: false, locateError: false, pasteError: false, lat: 0, lng: 0,
    root: null, els: null, fallback: null, hasFallback: false, sites: null, siteSel: null, writing: false,
    init() {
      this.root = this.$el; // in methods $el is the element that fired the event
      const ref = (n) => this.root.querySelector('[x-ref="' + n + '"]');
      this.els = { map: ref("map"), lat: ref("lat"), lng: ref("lng"), paste: ref("paste") };
      const ds = this.$el.dataset;
      this.fallback = [parseFloat(ds.fallbackLat), parseFloat(ds.fallbackLng)];
      this.hasFallback = ds.hasFallback === "1";
      try { this.sites = JSON.parse(ds.sites || "{}"); } catch { this.sites = {}; }
      this.siteSel = ds.siteFor ? document.getElementById(ds.siteFor) : null;
      if (this.siteSel) this.siteSel.addEventListener("change", () => this.siteChanged());
      this.readInputs();
      if (!window.L) { this.mapFailed = true; return; }
      // The map may start hidden (a closed <details>): build it once it has a size.
      const el = this.els.map;
      const ro = new ResizeObserver(() => {
        if (!el.isConnected) { ro.disconnect(); return; }
        if (!lf(this.root).map && el.offsetWidth) this.makeMap();
        else if (lf(this.root).map) lf(this.root).map.invalidateSize();
      });
      ro.observe(el);
    },
    readInputs() {
      const la = parseFloat(toASCII(this.els.lat.value)), lo = parseFloat(toASCII(this.els.lng.value));
      if (validLatLng(la, lo)) { this.lat = la; this.lng = lo; this.hasPin = true; } else this.hasPin = false;
    },
    makeMap() {
      lf(this.root).map = L.map(this.els.map, { zoomControl: true, attributionControl: true });
      lf(this.root).map.attributionControl.setPrefix(false);
      osmTiles(this.root.dataset.attribution, (failed) => { this.mapFailed = failed; }).addTo(lf(this.root).map);
      lf(this.root).map.on("click", (e) => { const p = e.latlng.wrap(); this.setPin(p.lat, p.lng, true); });
      if (this.hasPin) { lf(this.root).map.setView([this.lat, this.lng], 17); this.placeMarker(); } else {
        const c = this.siteCenter() || (this.hasFallback ? this.fallback : null);
        lf(this.root).map.setView(c || this.fallback, c ? 15 : 12);
      }
    },
    siteCenter() {
      if (!this.siteSel) return null;
      return this.sites[this.siteSel.value] || null;
    },
    siteChanged() {
      if (this.hasPin || !lf(this.root).map) return;
      const c = this.siteCenter();
      if (c) lf(this.root).map.setView(c, 15);
    },
    placeMarker() {
      if (!lf(this.root).map) return;
      if (lf(this.root).marker) { lf(this.root).marker.setLatLng([this.lat, this.lng]); return; }
      lf(this.root).marker = L.marker([this.lat, this.lng], { draggable: true, icon: pinIcon("kq-pin"), autoPan: true }).addTo(lf(this.root).map);
      lf(this.root).marker.on("dragend", () => { const p = lf(this.root).marker.getLatLng().wrap(); this.setPin(p.lat, p.lng, true); });
    },
    // setPin moves the pin; with write it also fills the inputs (and marks
    // the form as changed for the unsaved-changes warning).
    setPin(lat, lng, write) {
      this.lat = Math.round(lat * 1e6) / 1e6; this.lng = Math.round(lng * 1e6) / 1e6; this.hasPin = true;
      this.placeMarker();
      if (write) {
        this.els.lat.value = this.lat.toFixed(6); this.els.lng.value = this.lng.toFixed(6);
        this.touch();
      }
    },
    touch() {
      this.writing = true;
      this.els.lat.dispatchEvent(new Event("input", { bubbles: true }));
      this.writing = false;
    },
    typed() {
      if (this.writing) return;
      const latEl = this.els.lat, lngEl = this.els.lng;
      // A whole pair (or a link) pasted into the latitude box.
      if (lngEl.value.trim() === "" && /[,،\s@=]/.test(latEl.value.trim())) {
        const p = parseCoords(latEl.value);
        if (p) { this.setPin(p[0], p[1], true); if (lf(this.root).map) lf(this.root).map.setView(p, 17); return; }
      }
      if (latEl.value.trim() === "" && lngEl.value.trim() === "") { this.removePin(); return; }
      const la = parseFloat(toASCII(latEl.value).replace("٫", ".")), lo = parseFloat(toASCII(lngEl.value).replace("٫", "."));
      if (!validLatLng(la, lo)) return;
      this.setPin(la, lo, false);
      if (lf(this.root).map) lf(this.root).map.panTo([this.lat, this.lng]);
    },
    pasted() {
      const el = this.els.paste, v = el.value.trim();
      if (!v) { this.pasteError = false; return; }
      const p = parseCoords(v);
      if (!p) { this.pasteError = true; return; }
      this.pasteError = false;
      el.value = "";
      this.setPin(p[0], p[1], true);
      if (lf(this.root).map) lf(this.root).map.setView(p, 17);
    },
    locate() {
      this.locateError = false;
      if (!navigator.geolocation) { this.locateError = true; return; }
      this.locating = true;
      navigator.geolocation.getCurrentPosition((pos) => {
        this.locating = false;
        this.setPin(pos.coords.latitude, pos.coords.longitude, true);
        if (lf(this.root).map) lf(this.root).map.setView([this.lat, this.lng], 18);
      }, () => { this.locating = false; this.locateError = true; }, { enableHighAccuracy: true, timeout: 20000, maximumAge: 0 });
    },
    removePin() {
      this.hasPin = false;
      if (lf(this.root).marker) { lf(this.root).marker.remove(); lf(this.root).marker = null; }
    },
    clear() {
      this.removePin();
      this.els.lat.value = ""; this.els.lng.value = "";
      this.touch();
    },
    get googleUrl() {
      return this.hasPin ? `https://www.google.com/maps/search/?api=1&query=${this.lat.toFixed(6)},${this.lng.toFixed(6)}` : "#";
    },
  }));

  // A small read-only map: pinned locations (gold) and GPS fixes (sky) with
  // their accuracy circle.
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
        if (m.kind === "gps") {
          if (m.accuracy > 0) L.circle(ll, { radius: m.accuracy, color: "#93BBCA", weight: 1, fillOpacity: 0.15 }).addTo(lf(this.root).map);
          L.circleMarker(ll, { radius: 7, color: "#ffffff", weight: 2, fillColor: "#93BBCA", fillOpacity: 1 }).bindTooltip(m.label).addTo(lf(this.root).map);
        } else {
          L.marker(ll, { icon: pinIcon("kq-pin"), keyboard: false }).bindTooltip(m.label).addTo(lf(this.root).map);
        }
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
  // Report form: shows the near-miss or LTA section for the chosen kind and
  // previews the near-miss risk (same 3×3 matrix as domain.IncidentRisk).
  // data-risk-labels holds {low, medium, high} in the page language.
  Alpine.data("incidentForm", () => ({
    kind: "", severity: "", likelihood: "", labels: {},
    init() {
      const d = this.$el.dataset;
      this.kind = d.kind || ""; this.severity = d.severity || ""; this.likelihood = d.likelihood || "";
      try { this.labels = JSON.parse(d.riskLabels || "{}"); } catch { this.labels = {}; }
    },
    pickKind(e) { this.kind = e.target.value; },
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

function validLatLng(lat, lng) {
  return Number.isFinite(lat) && Number.isFinite(lng) && lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180;
}

// parseCoords reads "21.4133, 39.8933", Google Maps / OpenStreetMap links and
// degrees-minutes-seconds (21°24'47.9"N 39°53'35.9"E). Mirrors domain.ParseLatLng.
function parseCoords(raw) {
  const s = toASCII(raw).replace(/٫/g, ".").replace(/،/g, ",").replace(/−/g, "-").replace(/[\u200e\u200f]/g, "").trim();
  if (!s) return null;
  const n = "(-?\\d+(?:\\.\\d+)?)";
  const ok = (a, b) => (validLatLng(a, b) ? [Math.round(a * 1e6) / 1e6, Math.round(b * 1e6) / 1e6] : null);
  const pats = [
    new RegExp("!3d" + n + "!4d" + n),
    new RegExp("[?&](?:q|query|ll|destination|center|mlat)=" + n + "(?:\\s*(?:,|%2C|&mlon=)\\s*)" + n),
    new RegExp("@" + n + "," + n),
    new RegExp("#map=\\d+/" + n + "/" + n),
    new RegExp("^\\(?\\s*" + n + "\\s*°?\\s*(?:,|;|\\s)\\s*" + n + "\\s*°?\\s*\\)?$"),
  ];
  for (const re of pats) {
    const m = s.match(re);
    if (m) return ok(parseFloat(m[1]), parseFloat(m[2]));
  }
  const up = s.toUpperCase();
  const h = up.match(/^(\d+(?:\.\d+)?)\s*°?\s*([NS])\s*[,;\s]\s*(\d+(?:\.\d+)?)\s*°?\s*([EW])$/);
  if (h) return ok((h[2] === "S" ? -1 : 1) * parseFloat(h[1]), (h[4] === "W" ? -1 : 1) * parseFloat(h[3]));
  const dms = [...up.matchAll(/(\d+(?:\.\d+)?)\s*°\s*(?:(\d+(?:\.\d+)?)\s*['′’]\s*)?(?:(\d+(?:\.\d+)?)\s*(?:"|″|”|''|′′)\s*)?([NSEW])/g)];
  if (dms.length === 2) {
    let lat = null, lng = null;
    for (const m of dms) {
      const min = parseFloat(m[2] || "0"), sec = parseFloat(m[3] || "0");
      if (min >= 60 || sec >= 60) return null;
      let v = parseFloat(m[1]) + min / 60 + sec / 3600;
      if (m[4] === "S" || m[4] === "W") v = -v;
      if (m[4] === "N" || m[4] === "S") lat = v; else lng = v;
    }
    if (lat !== null && lng !== null) return ok(lat, lng);
  }
  return null;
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

function pinIcon(cls) {
  return L.divIcon({ className: cls, html: "<span></span>", iconSize: [28, 28], iconAnchor: [14, 28], tooltipAnchor: [0, -24] });
}

function message(key) { const t = document.getElementById("toast"); return (t && t.dataset[key]) || ""; }
function showToast(text, tone) {
  if (!text) return;
  document.body.dispatchEvent(new CustomEvent("toast", { detail: { message: text, tone } }));
}

// ------------------------------------------------------------------ everyday safety nets
// 1. A form can't be sent twice by tapping again on a slow connection.
document.addEventListener("submit", (e) => {
  const f = e.target;
  if (e.defaultPrevented || f.method.toLowerCase() !== "post" || f.target === "_blank" || f.hasAttribute("hx-post")) return;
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
  const queueable = (path) => /^\/inspections\/\d+\/(items\/\d+|header|photos)$/.test(path);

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
