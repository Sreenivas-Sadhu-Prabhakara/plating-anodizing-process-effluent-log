/* Plating / anodizing process & effluent log — the local interface.
 *
 * Every rule lives in the Go package behind /api: the hash chain, the limit
 * snapshotting, the assessment of a reading, the consent alert tiers. This file
 * reads the answers and draws them; it works nothing out for itself, so there
 * is no second copy of a rule to drift out of step with the one that is tested.
 *
 * Everything is built with createElement and textContent, never innerHTML with
 * user data: an operator's note, a parameter name or a consent number goes into
 * the page as text and never as markup. */
(function () {
  "use strict";

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function val(id) { var n = byId(id); return n ? n.value.trim() : ""; }

  function flash(msg, level) {
    var box = byId("flash");
    box.textContent = msg || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !msg;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body) {
    var opts = { method: method, headers: {} };
    if (body !== undefined) { opts.headers["Content-Type"] = "application/json"; opts.body = JSON.stringify(body); }
    return fetch(path, opts).then(function (res) {
      var type = res.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!res.ok) throw new Error("the tool returned " + res.status);
        return res.text();
      }
      return res.json().then(function (p) {
        if (!res.ok) throw new Error((p && p.error) || ("the tool returned " + res.status));
        return p;
      });
    });
  }

  var state = null;

  /* ---------- tabs ---------- */
  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      var p = byId("panel-" + b.getAttribute("data-tab"));
      if (p) p.hidden = !on;
    });
    flash("");
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  /* ---------- load & render ---------- */
  function load() {
    var q = "";
    var asof = val("c-asof");
    if (asof) q = "?asOf=" + encodeURIComponent(asof);
    return api("GET", "/api/state" + q).then(function (s) { state = s; render(); }).catch(fail);
  }

  function render() {
    renderVerifyBanner(byId("verify-banner"), true);
    renderSummary();
    renderOverviewOOS();
    renderBatches();
    renderEffluent();
    renderLimits();
    renderShelfCounts();
    renderConsents();
    renderVerifyBanner(byId("verify-detail"), false);
    fillSettings();
    byId("data-file-full").textContent = state.dataFile;
  }

  function countCard(n, label, cls) {
    var c = el("div", "c" + (cls ? " " + cls : ""));
    c.appendChild(el("div", "n", n));
    c.appendChild(el("div", "l", label));
    return c;
  }

  function renderSummary() {
    var host = byId("summary-counts"); clear(host);
    var s = state.summary;
    host.appendChild(countCard(s.batches, "Batches logged"));
    host.appendChild(countCard(s.effluentSamples, "Effluent samples"));
    host.appendChild(countCard(s.samplesOutOfSpec, "Samples out of spec", s.samplesOutOfSpec > 0 ? "red" : "green"));
    host.appendChild(countCard(s.paramsNotAssessed, "Readings not assessed", s.paramsNotAssessed > 0 ? "amber" : "grey"));
    host.appendChild(countCard(s.paramsUnverified, "Judged by unverified limits", s.paramsUnverified > 0 ? "amber" : "grey"));
    host.appendChild(countCard(s.corrections, "Corrections on record"));
  }

  function renderVerifyBanner(host, short) {
    clear(host);
    var v = state.verify;
    var box, tone, head, sub;
    if (v.count === 0) { tone = "unknown"; head = "No entries yet"; sub = "The log is empty. Record a batch or an effluent sample to start the chain."; }
    else if (v.ok) { tone = "yes"; head = "Log verified"; sub = v.count + (v.count === 1 ? " entry" : " entries") + " — the hash chain is intact end to end."; }
    else { tone = "no"; head = "Log FAILED verification"; sub = v.reason + " Everything from that entry on is in doubt; restore your backup."; }
    box = el("div", "verdict " + tone);
    box.appendChild(el("p", "k", short ? "Integrity" : "Chain check"));
    box.appendChild(el("p", "v", head));
    box.appendChild(el("p", "sub", sub));
    host.appendChild(box);
  }

  function renderOverviewOOS() {
    var host = byId("overview-oos"); clear(host);
    var any = false;
    (state.effluent || []).forEach(function (v) {
      if (v.outOfSpec > 0) { any = true; host.appendChild(effluentCard(v)); }
    });
    if (!any) host.appendChild(el("p", "empty", "No effluent sample on the current log has a reading out of its range. (Readings with no limit set are not counted here — see the effluent log, where they are marked not assessed.)"));
  }

  /* ---------- record cards ---------- */

  function metaLine(e) {
    var bits = [];
    if (e.operator) bits.push("by " + e.operator);
    if (e.supersedes) bits.push("corrects entry " + e.supersedes);
    return bits.join(" · ");
  }

  function recHead(e, title) {
    var top = el("div", "top");
    top.appendChild(el("span", "seq", "#" + e.seq));
    top.appendChild(el("span", "title", title));
    top.appendChild(el("span", "when", "event " + (e.eventDate || "—")));
    return top;
  }

  function correctButton(formPrefix, seq) {
    var b = el("button", null, "Correct this entry");
    b.type = "button";
    b.addEventListener("click", function () {
      var tab = formPrefix === "b" ? "batches" : "effluent";
      show(tab);
      var sup = byId(formPrefix + "-supersedes");
      sup.value = seq;
      var det = sup.closest("details"); if (det) det.open = true;
      byId(formPrefix + "-reason").focus();
    });
    return b;
  }

  function batchCard(b) {
    var e = b.entry;
    var card = el("div", "rec");
    card.appendChild(recHead(e, e.process || e.line || e.batchRef || "Batch"));
    var m = metaLine(e); if (m) card.appendChild(el("p", "meta", m));
    var dl = el("dl");
    addDD(dl, "Line / bath", e.line || "—");
    addDD(dl, "Batch ref", e.batchRef || "—");
    addDD(dl, "Process", e.process || "—");
    card.appendChild(dl);
    if (e.readings && e.readings.length) {
      var ul = el("ul", "params");
      e.readings.forEach(function (r) {
        var li = el("li");
        li.appendChild(el("span", "pname", r.name));
        li.appendChild(el("span", "pval", r.value + (r.unit ? " " + r.unit : "")));
        ul.appendChild(li);
      });
      card.appendChild(ul);
    }
    if (e.note) card.appendChild(el("p", "reason", e.note));
    if (e.reason) card.appendChild(el("p", "reason", "Correction reason: " + e.reason));
    card.appendChild(recat(e));
    var act = el("div", "actions"); act.appendChild(correctButton("b", e.seq)); card.appendChild(act);
    return card;
  }

  function effluentCard(v) {
    var e = v.entry;
    var card = el("div", "rec" + (v.outOfSpec > 0 ? " oos" : ""));
    card.appendChild(recHead(e, e.samplePoint || "Effluent sample"));
    var m = metaLine(e); if (m) card.appendChild(el("p", "meta", m));
    var ul = el("ul", "params");
    (v.assessments || []).forEach(function (a) {
      var r = a.reading, li = el("li");
      li.appendChild(el("span", "pname", r.param));
      li.appendChild(el("span", "pval", r.value + (r.unit ? " " + r.unit : "")));
      li.appendChild(assessChip(a.assessment));
      if (r.hasLimit && !r.limitVerified) li.appendChild(el("span", "basis convention", "unverified limit"));
      if (a.unitMismatch) li.appendChild(el("span", "basis convention", "units differ — check"));
      li.appendChild(el("span", "plim", limitText(r)));
      ul.appendChild(li);
    });
    card.appendChild(ul);
    if (e.note) card.appendChild(el("p", "reason", e.note));
    if (e.reason) card.appendChild(el("p", "reason", "Correction reason: " + e.reason));
    card.appendChild(recat(e));
    var act = el("div", "actions"); act.appendChild(correctButton("e", e.seq)); card.appendChild(act);
    return card;
  }

  function recat(e) {
    return el("p", "recat", "sealed " + (e.recordedAt || "") + " · hash " + (e.hash ? e.hash.slice(0, 12) + "…" : ""));
  }

  function limitText(r) {
    if (!r.hasLimit) return "No limit on file for this parameter — not assessed.";
    var parts = [];
    if (r.limitMin) parts.push("min " + r.limitMin);
    if (r.limitMax) parts.push("max " + r.limitMax);
    var t = "Limit in force when recorded: " + parts.join(", ") + (r.limitUnit ? " " + r.limitUnit : "");
    if (r.limitSource) t += " (" + r.limitSource + ")";
    return t;
  }

  function assessChip(a) {
    if (a === "within") return el("span", "chip green", "within limit");
    if (a === "exceeds") return el("span", "chip red", "EXCEEDS limit");
    if (a === "belowRange") return el("span", "chip red", "below range");
    return el("span", "chip", "not assessed — no limit set");
  }

  function addDD(dl, label, value) {
    var d = el("div");
    d.appendChild(el("dt", null, label));
    d.appendChild(el("dd", null, value));
    dl.appendChild(d);
  }

  function renderBatches() {
    var host = byId("batch-list"); clear(host);
    var rows = state.batches || [];
    if (!rows.length) { host.appendChild(el("p", "empty", "No batch recorded yet. Fill in the form below; the dates and numbers come from your own shop floor.")); return; }
    rows.forEach(function (b) { host.appendChild(batchCard(b)); });
  }

  function renderEffluent() {
    var host = byId("effluent-list"); clear(host);
    var rows = state.effluent || [];
    if (!rows.length) { host.appendChild(el("p", "empty", "No effluent sample recorded yet.")); return; }
    rows.forEach(function (v) { host.appendChild(effluentCard(v)); });
  }

  /* ---------- limits ---------- */
  function renderLimits() {
    var host = byId("limit-list"); clear(host);
    var rows = state.limits || [];
    if (!rows.length) { host.appendChild(el("p", "empty", "No limits entered. This tool ships none on purpose. Add your own below, each with its source and effective date.")); return; }
    rows.forEach(function (lim) {
      var card = el("div", "rec");
      var top = el("div", "top");
      top.appendChild(el("span", "title", lim.param));
      if (lim.unit) top.appendChild(el("span", "when", lim.unit));
      top.appendChild(el("span", lim.verified ? "basis verified" : "basis convention", lim.verified ? "confirmed" : "unverified"));
      card.appendChild(top);
      var parts = [];
      if (lim.min) parts.push("min " + lim.min);
      if (lim.max) parts.push("max " + lim.max);
      card.appendChild(el("p", "meta", parts.join(", ") + (lim.unit ? " " + lim.unit : "")));
      if (lim.source || lim.sourceDate) card.appendChild(el("p", "reason", [lim.source, lim.sourceDate].filter(Boolean).join(" · ")));
      var act = el("div", "actions");
      var edit = el("button", null, "Edit"); edit.type = "button";
      edit.addEventListener("click", function () { fillLimitForm(lim); show("limits"); byId("l-param").focus(); });
      var del = el("button", null, "Remove"); del.type = "button";
      del.addEventListener("click", function () {
        api("DELETE", "/api/limit?param=" + encodeURIComponent(lim.param)).then(function () { flash("Limit removed. Readings already recorded keep the limit they were sealed with.", "ok"); return load(); }).catch(fail);
      });
      act.appendChild(edit); act.appendChild(del); card.appendChild(act);
      host.appendChild(card);
    });
  }

  function fillLimitForm(lim) {
    byId("l-param").value = lim.param || "";
    byId("l-unit").value = lim.unit || "";
    byId("l-min").value = lim.min || "";
    byId("l-max").value = lim.max || "";
    byId("l-source").value = lim.source || "";
    byId("l-sourcedate").value = lim.sourceDate || "";
    byId("l-verified").checked = !!lim.verified;
  }

  /* ---------- consents ---------- */
  function renderShelfCounts() {
    var host = byId("shelf-counts"); clear(host);
    var c = (state.shelf && state.shelf.counts) || { lapsed: 0, urgent: 0, soon: 0, unknown: 0, ok: 0, total: 0 };
    host.appendChild(countCard(c.lapsed, "Lapsed", c.lapsed > 0 ? "red" : "grey"));
    host.appendChild(countCard(c.urgent, "Urgent", c.urgent > 0 ? "red" : "grey"));
    host.appendChild(countCard(c.soon, "Coming up", c.soon > 0 ? "amber" : "grey"));
    host.appendChild(countCard(c.unknown, "No date", c.unknown > 0 ? "amber" : "grey"));
    host.appendChild(countCard(c.ok, "In hand", "green"));
  }

  function statusChip(s) {
    var cls = s.colour === "red" ? "red" : s.colour === "amber" ? "amber" : s.colour === "green" ? "green" : "";
    return el("span", "chip " + cls, s.label);
  }

  function renderConsents() {
    var host = byId("consent-list"); clear(host);
    var rows = (state.shelf && state.shelf.rows) || [];
    if (!rows.length) { host.appendChild(el("p", "empty", "No consents on the shelf yet. Add your Consent to Operate, hazardous-waste authorisation, ENRO/DENR permit and the like below.")); return; }
    rows.forEach(function (row) {
      var c = row.consent;
      var worst = row.worst.colour;
      var card = el("div", "rec" + (worst === "red" ? " oos" : ""));
      var top = el("div", "top");
      top.appendChild(el("span", "title", c.label));
      card.appendChild(top);
      if (c.authority || c.number) card.appendChild(el("p", "meta", [c.authority, c.number].filter(Boolean).join(" · ")));
      var ul = el("ul", "params");
      var li1 = el("li");
      li1.appendChild(el("span", "pname", "Validity"));
      if (c.validUntilCancelled) {
        li1.appendChild(el("span", "chip", "valid until cancelled"));
        if (c.validUntil) li1.appendChild(el("span", "plim", "Printed validity " + c.validUntil + " (historical under the 2026 rule)."));
      } else {
        li1.appendChild(statusChip(row.validStatus));
        if (c.validUntil) li1.appendChild(el("span", "plim", "Valid until " + c.validUntil + "."));
        else li1.appendChild(el("span", "plim", "No validity date recorded."));
      }
      ul.appendChild(li1);
      var li2 = el("li");
      li2.appendChild(el("span", "pname", "Fee"));
      li2.appendChild(statusChip(row.feeStatus));
      li2.appendChild(el("span", "plim", c.feePaidUntil ? "Fee paid until " + c.feePaidUntil + "." : "No fee-paid-until date recorded."));
      ul.appendChild(li2);
      card.appendChild(ul);
      if (c.docRef) card.appendChild(el("p", "reason", "Paper kept at: " + c.docRef));
      if (c.notes) card.appendChild(el("p", "reason", c.notes));
      var act = el("div", "actions");
      var edit = el("button", null, "Edit"); edit.type = "button";
      edit.addEventListener("click", function () { fillConsentForm(c); show("consents"); byId("c-label").focus(); });
      var del = el("button", null, "Remove"); del.type = "button";
      del.addEventListener("click", function () { api("DELETE", "/api/consent?id=" + encodeURIComponent(c.id)).then(function () { flash("Consent removed.", "ok"); return load(); }).catch(fail); });
      act.appendChild(edit); act.appendChild(del); card.appendChild(act);
      host.appendChild(card);
    });
  }

  function fillConsentForm(c) {
    byId("c-id").value = c.id || "";
    byId("c-label").value = c.label || "";
    byId("c-authority").value = c.authority || "";
    byId("c-number").value = c.number || "";
    byId("c-issued").value = c.issuedOn || "";
    byId("c-validuntil").value = c.validUntil || "";
    byId("c-cancelled").checked = !!c.validUntilCancelled;
    byId("c-fee").value = c.feePaidUntil || "";
    byId("c-docref").value = c.docRef || "";
    byId("c-notes").value = c.notes || "";
  }

  /* ---------- settings ---------- */
  function fillSettings() {
    byId("s-name").value = state.shop.name || "";
    byId("s-locality").value = state.shop.locality || "";
    byId("s-board").value = state.shop.board || "";
    byId("s-notice").value = state.tiers.noticeDays;
    byId("s-warn").value = state.tiers.warnDays;
    byId("s-urgent").value = state.tiers.urgentDays;
  }

  /* ---------- dynamic row editors ---------- */
  function editRow(kind) {
    var row = el("div", "editrow");
    var nameLabel = kind === "param" ? "Parameter" : "Reading";
    var f1 = el("div", "field"); var i1 = el("input"); i1.type = "text"; i1.className = "ri-name"; i1.maxLength = 120;
    i1.placeholder = kind === "param" ? "Total chromium" : "Bath temperature";
    i1.setAttribute("aria-label", nameLabel);
    var l1 = el("label", null, nameLabel); f1.appendChild(l1); f1.appendChild(wrapInp(i1));
    var f2 = el("div", "field"); var i2 = el("input"); i2.type = "number"; i2.step = "any"; i2.className = "ri-value";
    i2.setAttribute("aria-label", nameLabel + " value");
    var l2 = el("label", null, "Value"); f2.appendChild(l2); f2.appendChild(wrapInp(i2));
    var f3 = el("div", "field"); var i3 = el("input"); i3.type = "text"; i3.className = "ri-unit"; i3.maxLength = 40;
    i3.placeholder = kind === "param" ? "mg/L" : "°C";
    i3.setAttribute("aria-label", nameLabel + " unit");
    var l3 = el("label", null, "Unit"); f3.appendChild(l3); f3.appendChild(wrapInp(i3));
    var rm = el("button", "rm", "Remove"); rm.type = "button";
    rm.addEventListener("click", function () { row.remove(); });
    row.appendChild(f1); row.appendChild(f2); row.appendChild(f3); row.appendChild(rm);
    if (kind === "param") {
      var hint = el("div", "limhint"); row.appendChild(hint);
      i1.addEventListener("input", function () { hint.textContent = limitHintFor(i1.value); });
    }
    return row;
  }
  function wrapInp(input) { var w = el("div", "inp"); w.appendChild(input); return w; }

  function canonKey(s) { return String(s).toLowerCase().replace(/[^a-z0-9]/g, ""); }
  function limitHintFor(name) {
    var key = canonKey(name);
    if (!key || !state) return "";
    var found = (state.limits || []).filter(function (l) { return canonKey(l.param) === key; })[0];
    if (!found) return "No limit on file for this parameter yet — this reading will be recorded but not assessed.";
    var parts = [];
    if (found.min) parts.push("min " + found.min);
    if (found.max) parts.push("max " + found.max);
    return "Will be judged against " + parts.join(", ") + (found.unit ? " " + found.unit : "") + (found.verified ? " (confirmed)" : " (unverified)") + ".";
  }

  function collectRows(hostId) {
    var out = [];
    Array.prototype.slice.call(byId(hostId).querySelectorAll(".editrow")).forEach(function (row) {
      var name = row.querySelector(".ri-name").value.trim();
      var value = row.querySelector(".ri-value").value.trim();
      var unit = row.querySelector(".ri-unit").value.trim();
      if (!name && !value && !unit) return; // a wholly empty row is ignored
      out.push({ name: name, value: value, unit: unit });
    });
    return out;
  }

  function supersedesOf(id) { var v = parseInt(val(id), 10); return isNaN(v) ? 0 : v; }

  /* ---------- wire the forms ---------- */
  byId("b-add-reading").addEventListener("click", function () { byId("b-readings").appendChild(editRow("reading")); });
  byId("e-add-param").addEventListener("click", function () { byId("e-params").appendChild(editRow("param")); });

  byId("batch-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var rows = collectRows("b-readings").map(function (r) { return { name: r.name, value: r.value, unit: r.unit }; });
    var entry = {
      type: "batch", eventDate: val("b-date"), operator: val("b-operator"),
      line: val("b-line"), batchRef: val("b-ref"), process: val("b-process"),
      readings: rows, note: val("b-note"),
      supersedes: supersedesOf("b-supersedes"), reason: val("b-reason")
    };
    api("POST", "/api/entry", entry).then(function (saved) {
      flash("Batch recorded as entry #" + saved.seq + " and sealed into the chain.", "ok");
      byId("batch-form").reset(); resetRows("b-readings", "reading");
      return load();
    }).catch(fail);
  });
  byId("batch-form").addEventListener("reset", function () { setTimeout(function () { resetRows("b-readings", "reading"); }, 0); });

  byId("effluent-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var rows = collectRows("e-params").map(function (r) { return { param: r.name, value: r.value, unit: r.unit }; });
    var entry = {
      type: "effluent", eventDate: val("e-date"), operator: val("e-operator"),
      samplePoint: val("e-point"), params: rows, note: val("e-note"),
      supersedes: supersedesOf("e-supersedes"), reason: val("e-reason")
    };
    api("POST", "/api/entry", entry).then(function (saved) {
      byId("effluent-form").reset(); resetRows("e-params", "param");
      return load().then(function () {
        // Read the server's own verdict for the entry just sealed; the flash
        // never works the assessment out for itself.
        var v = (state.effluent || []).filter(function (x) { return x.entry.seq === saved.seq; })[0];
        var oos = v ? v.outOfSpec : 0;
        var na = v ? v.notAssessed : 0;
        var msg = "Sample recorded as entry #" + saved.seq + ".";
        if (oos) msg += " " + oos + " reading(s) OUT OF SPEC.";
        if (na) msg += " " + na + " reading(s) not assessed (no limit on file).";
        flash(msg, oos ? "bad" : "ok");
      });
    }).catch(fail);
  });
  byId("effluent-form").addEventListener("reset", function () { setTimeout(function () { resetRows("e-params", "param"); }, 0); });

  function resetRows(hostId, kind) {
    var host = byId(hostId); clear(host); host.appendChild(editRow(kind));
  }

  byId("limit-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var lim = {
      param: val("l-param"), unit: val("l-unit"),
      min: val("l-min"), max: val("l-max"),
      source: val("l-source"), sourceDate: val("l-sourcedate"),
      verified: byId("l-verified").checked
    };
    api("POST", "/api/limit", lim).then(function () {
      flash("Limit saved for " + lim.param + ".", "ok");
      byId("limit-form").reset();
      return load();
    }).catch(fail);
  });

  byId("consent-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var c = {
      id: val("c-id"), label: val("c-label"), authority: val("c-authority"), number: val("c-number"),
      issuedOn: val("c-issued"), validUntil: val("c-validuntil"), validUntilCancelled: byId("c-cancelled").checked,
      feePaidUntil: val("c-fee"), docRef: val("c-docref"), notes: val("c-notes")
    };
    api("POST", "/api/consent", c).then(function () {
      flash("Consent saved.", "ok");
      byId("consent-form").reset(); byId("c-id").value = "";
      return load();
    }).catch(fail);
  });
  byId("c-clear").addEventListener("click", function () { byId("consent-form").reset(); byId("c-id").value = ""; });

  byId("settings-save").addEventListener("click", function () {
    var body = {
      shop: { name: val("s-name"), locality: val("s-locality"), board: val("s-board"), note: "" },
      tiers: { noticeDays: parseInt(val("s-notice"), 10) || 0, warnDays: parseInt(val("s-warn"), 10) || 0, urgentDays: parseInt(val("s-urgent"), 10) || 0 }
    };
    api("PUT", "/api/settings", body).then(function (s) { state = s; render(); flash("Settings saved.", "ok"); }).catch(fail);
  });

  byId("c-asof-run").addEventListener("click", function () { load(); });
  byId("verify-run").addEventListener("click", function () { load().then(function () { flash("Re-checked the chain.", "ok"); }); });

  /* ---------- go ---------- */
  resetRows("b-readings", "reading");
  resetRows("e-params", "param");
  load();
})();
