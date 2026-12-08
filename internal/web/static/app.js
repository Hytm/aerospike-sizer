// Aerospike Sizer — the form drives /api/plan: every figure and explanation comes from the server.
// The page is English; a French dictionary (static/i18n/fr.json) translates it on demand (T32).
(function () {
  "use strict";

  var RESOURCES = [
    { key: "storage", ceiling: "storage_fill" },
    { key: "ram", ceiling: "ram_fill" },
    { key: "cpu", ceiling: "cpu_target" },
    { key: "iops", ceiling: "io_target" }
  ];
  var FIT = { ok: "sev-ok", tight: "sev-warning", insufficient: "sev-critical" };

  var defaults = null;   // the form as the interface opens
  var providers = [];    // catalog
  var pricesAsOf = "";   // date of the reference prices
  var ratesAsOf = "";    // date of the default network rates
  var livePrices = {};   // provider key → this server looks its prices up live
  var pricesTerms = {};  // provider key → the one-year commitment priced (catalog.PricesTerms)
  var shadowAsOf = "";   // date of the reference prices of the shadow volumes
  var tight = 0.85;      // load above which a resource is tight (sizing.TightLoad)
  var tolerance = 1e-12; // relative error of the arithmetic a load may carry (sizing.RatioTolerance)
  var minPerRack = 2;    // nodes a rack should hold at least (sizing.MinNodesPerRack)
  var bestPerRack = 3;   // … and ideally (sizing.BestNodesPerRack): the floor of the dense option
  var req = null;        // the form: workload, node, hypotheses, network
  var rows = [];         // configurations added by the user
  var auto = [];         // providers whose recommended configuration is listed
  var hidden = {};       // id of an alternative or of a dense option → dismissed
  var last = null;       // last answer
  var prefill = null;    // what the URL prefilled: source, count, way back
  var seq = 0, timer = null, poll = null, polls = 0, nextId = 1, addNodesTouched = false;

  function $(id) { return document.getElementById(id); }
  function clone(o) { return JSON.parse(JSON.stringify(o)); }
  function esc(s) {
    return String(s).replace(/[&<>"']/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c];
    });
  }
  // getPath reads a field by its path, through the fields the objects hold themselves: a path a URL
  // names never reaches what they inherit (constructor, __proto__).
  function getPath(o, path) {
    return path.split(".").reduce(function (v, k) {
      return v != null && Object.prototype.hasOwnProperty.call(v, k) ? v[k] : undefined;
    }, o);
  }
  function setPath(o, path, value) {
    var keys = path.split("."), leaf = keys.pop();
    keys.reduce(function (v, k) { return v[k]; }, o)[leaf] = value;
  }

  // ---- Languages ----

  var LANGS = { en: "en-US", fr: "fr-FR" }; // language → locale of its numbers
  var DOCS = "https://github.com/Hytm/aerospike-sizer/blob/main/docs/"; // the documentation, one folder per language
  var lang = "en";
  var dict = { en: {}, fr: {} };      // the texts the script composes (en, fr) and the page's French (fr)
  var originals = new WeakMap();      // element → its English, kept when first translated

  // t words a text of the script in the current language, its {values} filled in.
  function t(key, values) { return fill(dict[lang][key] || dict.en[key] || key, values); }

  // fill puts the values in their placeholders in one pass, so that a value is never read as a
  // placeholder.
  function fill(s, values) {
    return s.replace(/\{([a-z_]+)\}/g, function (p, name) {
      return values && name in values ? String(values[name]) : p;
    });
  }

  // chosenLang is the language asked: ?lang= in the URL, else the one kept by the browser, else
  // English.
  function chosenLang() {
    var asked = new URLSearchParams(window.location.search).get("lang");
    if (!asked) { try { asked = localStorage.getItem("sizer.lang"); } catch (e) { asked = ""; } }
    return LANGS[asked] ? asked : "en";
  }

  // applyStatic translates the page's own text: the content of every [data-i18n] element and the
  // attributes named by data-i18n-<attribute>, from the dictionary in French, from the originals
  // kept at the first translation in English.
  function applyStatic() {
    document.querySelectorAll("[data-i18n]").forEach(function (el) {
      if (!originals.has(el)) originals.set(el, { html: el.innerHTML });
      var fr = dict.fr[el.getAttribute("data-i18n")];
      el.innerHTML = lang === "fr" && fr ? fr : originals.get(el).html;
    });
    ["title", "aria-label"].forEach(function (attr) {
      document.querySelectorAll("[data-i18n-" + attr + "]").forEach(function (el) {
        var kept = originals.get(el) || {};
        if (!(attr in kept)) { kept[attr] = el.getAttribute(attr); originals.set(el, kept); }
        var fr = dict.fr[el.getAttribute("data-i18n-" + attr)];
        el.setAttribute(attr, lang === "fr" && fr ? fr : kept[attr]);
      });
    });
    document.documentElement.lang = lang;
    markSeg($("lang"), lang);
    $("helpDocs").href = DOCS + lang + "/interface.md";
  }

  // setLang switches the language and draws the page again in it, form and results alike.
  function setLang(l) {
    lang = LANGS[l] ? l : "en";
    try { localStorage.setItem("sizer.lang", lang); } catch (e) { /* private mode: not kept */ }
    applyStatic();
    if ($("help").open) showHelp();
    if (!defaults) return;
    buildPricing();
    buildNetTable();
    fillAddForm();
    fillForm();
    $("pricesNote").textContent = pricesNote(req.pricing.basis, req.workload.shadow);
    renderPrefilled();
    if (last) render(last);
  }

  // ---- Numbers and units ----

  function num(v, decimals) {
    return v.toLocaleString(LANGS[lang], { minimumFractionDigits: decimals, maximumFractionDigits: decimals });
  }
  var UNITS = {
    en: { si: ["B", "KB", "MB", "GB", "TB", "PB"], iec: ["B", "KiB", "MiB", "GiB", "TiB", "PiB"] },
    fr: { si: ["o", "Ko", "Mo", "Go", "To", "Po"], iec: ["o", "Kio", "Mio", "Gio", "Tio", "Pio"] }
  };
  function scaled(b, base, names) {
    var i = 0;
    while (Math.abs(b) >= base && i < names.length - 1) { b /= base; i++; }
    return (i === 0 ? num(Math.round(b), 0) : num(b, 2)) + " " + names[i];
  }
  function si(b) { return scaled(b, 1000, UNITS[lang].si); }
  function iec(b) { return scaled(b, 1024, UNITS[lang].iec); }
  function count(n) { return num(Math.round(n), 0); }
  // plain writes a figure as given, to two decimals at most unless told otherwise: 3,750, 402.65, 0.0803.
  function plain(v, decimals) { return v.toLocaleString(LANGS[lang], { maximumFractionDigits: decimals || 2 }); }
  function usd(n) { return lang === "fr" ? count(n) + " $" : "$" + count(n); }
  function usdExact(n, decimals) { return lang === "fr" ? num(n, decimals) + " $" : "$" + num(n, decimals); }
  function pctText(s) { return lang === "fr" ? s + " %" : s + "%"; }
  function pct(f) { return pctText(num(Math.round(f * 100), 0)); }
  function pctTenth(f) { return pctText(num(f * 100, 1).replace(/[.,]0$/, "")); } // a measured share: 99.6%, not 100%
  function amount(key, v) {
    return key === "storage" ? si(v) : key === "ram" ? iec(v) : key === "cpu" ? num(v, 1) + " vCPU" : count(v);
  }

  // ---- Texts of the server ----

  // KINDS gives what each argument of a message holds (sizing.argKinds), and so how it is written.
  var KINDS = {
    resource: "resource", demand: "amount", needed: "amount", usable: "amount", bytes: "bytes",
    count: "count", tps: "count", ops_per_vcpu: "count", sprigs: "count", support_sprigs: "count", blocks: "count",
    rf: "count", nodes: "count", min_nodes: "count", racks: "count", azs: "count", per_rack: "count",
    min_per_rack: "count", best_per_rack: "count", cross_racks: "count", extra: "count", regions: "count", one_in: "count",
    growth: "share", fill: "share", load: "share", os_reserve_pct: "share", share: "share", hit: "share", stored: "share", gain: "share",
    found: "share_tenth", os_reserve_gib: "gib"
  };
  // ON_DRIVES are the items whose bytes are on the drives, in decimal units; the others are in memory.
  var ON_DRIVES = { "part.records": true, "part.flash_index": true, "part.flash_index_support": true, "part.flash_sindex": true };

  // argText writes an argument of a message by its kind.
  function argText(m, name) {
    var v = m.args[name];
    switch (KINDS[name]) {
      case "resource": return t("msg.resource." + v);
      case "amount": return amount(m.args.resource, v) + (m.args.resource === "iops" ? " IOPS" : ""); // as the server's English names them
      case "bytes": return ON_DRIVES[m.code] ? si(v) : iec(v);
      case "count": return count(v);
      case "share": return pct(v);
      case "share_tenth": return pctTenth(v);
      case "gib": return count(v) + " " + UNITS[lang].iec[3];
      default: return String(v);
    }
  }

  // words writes a message of the server: its English in English; in French, the wording of its
  // code with its values, its items joined with commas, or its English for a code without one.
  function words(m) {
    var tpl = dict[lang]["msg." + m.code];
    if (lang === "en" || !tpl) return m.text;
    var values = {};
    if (m.parts) values.parts = m.parts.map(words).join(", ");
    Object.keys(m.args || {}).forEach(function (name) { values[name] = argText(m, name); });
    return fill(tpl, values);
  }

  // texts returns the texts of the server in the current language: its English, or the wording of
  // their messages when they come one for one.
  function texts(english, messages) {
    if (lang === "en" || !messages || messages.length !== english.length) return english;
    return messages.map(words);
  }

  // joined returns a text the server joins from several messages with spaces, in the current
  // language.
  function joined(english, messages) {
    return lang === "en" || !messages || !messages.length ? english : messages.map(words).join(" ");
  }

  // CLAMP_UNITS are the units of the fields a note of bounds quotes, as the server's note writes
  // them (plan.inputs): bytes, GiB, TB, a multiplier. A share takes its percent from the scale of
  // its field, a rate its $ per GB from its path.
  var CLAMP_UNITS = {
    "workload.object_size": "b", "hypotheses.index_bytes": "b", "hypotheses.record_overhead": "b",
    "hypotheses.sprig_ram_bytes": "b", "hypotheses.sindex_entry_bytes": "b",
    "node.ram_gib": "gib", "hypotheses.os_reserve_gib": "gib", "node.storage_tb": "tb",
    "hypotheses.defrag_mult": "x", "hypotheses.sindex_sparseness": "x"
  };
  function clampUnit(field) {
    switch (/^network\.(rates|region_rates)\./.test(field) ? "rate" : CLAMP_UNITS[field]) {
      case "b": return " " + UNITS[lang].si[0];
      case "gib": return " " + UNITS[lang].iec[3];
      case "tb": return " " + UNITS[lang].si[4];
      case "x": return "×";
      case "rate": return " $/" + UNITS[lang].si[3];
      default: return "";
    }
  }

  // clampText words the note of an input the server moved into its bounds: the server's in
  // English; in French, the field as the page labels it, the value given and the bound it passed,
  // above or below, in the unit of the field.
  function clampText(c) {
    if (lang === "en") return c.note;
    var label = dict.fr["field." + c.field];
    if (!label) {
      var m = /^network\.(rates|region_rates)\.(\w+)$/.exec(c.field), p = m && providers.find(function (x) { return x.key === m[2]; });
      label = p ? fill(dict.fr["field.network." + m[1]], { provider: p.label }) : c.field;
    }
    var input = document.querySelector('[data-path="' + c.field + '"]'), scale = input ? scaleOf(input) : 1;
    var write = function (v) {
      var shown = v * scale, text = num(shown, 3).replace(/([.,]\d*?)0+$/, "$1").replace(/[.,]$/, "");
      return scale === 100 ? pctText(text) : text + clampUnit(c.field);
    };
    return t(c.used < c.given ? "clamp.above" : "clamp.below", { label: label, given: write(c.given), used: write(c.used) });
  }

  function showFailure(err) {
    $("failure").textContent = t("failure", { error: err.message });
    $("failure").hidden = false;
  }

  // ---- Form ↔ request ----

  function fields() { return document.querySelectorAll("[data-path]"); }
  function scaleOf(el) { return parseFloat(el.getAttribute("data-scale") || "1"); }
  // A slider marked data-saved shows the share a compression saves: 1 − the stored share it edits.
  function saved(el) { return el.hasAttribute("data-saved"); }
  function shown(el, v) { return +((saved(el) ? 1 - v : v) * scaleOf(el)).toFixed(6); }
  function read(el, v) { return saved(el) ? +(1 - v).toFixed(6) : v; }

  function fillForm() {
    fields().forEach(function (el) {
      var v = getPath(req, el.getAttribute("data-path"));
      if (el.classList.contains("seg")) {
        markSeg(el, String(v));
      } else if (el.tagName === "SELECT") {
        el.value = v;
      } else if (el.type === "checkbox") {
        el.checked = !!v;
      } else if (el.type === "range") {
        showRange(el, v);
      } else {
        el.value = v == null ? "" : shown(el, v); // a field that follows the engine until given (NULLABLE)
      }
    });
    $("storageCompression").checked = req.hypotheses.compression < 1;
    refreshDependents();
  }

  // showRange puts a slider at its value and writes it next to it. A value prefilled outside the
  // range (a link) widens the range, so that the form shows what the estimate uses. The storage
  // compression slider keeps its position while that compression is off (nothing saved: the
  // stored share is 1), ready for its toggle.
  function showRange(el, v) {
    if (saved(el) && v >= 1) { labelRange(el); return; }
    var value = shown(el, v);
    if (!el.hasAttribute("data-min")) { el.setAttribute("data-min", el.min); el.setAttribute("data-max", el.max); }
    el.min = Math.min(+el.getAttribute("data-min"), value);
    el.max = Math.max(+el.getAttribute("data-max"), value);
    el.value = value;
    labelRange(el);
  }

  function labelRange(el) {
    var box = el.closest(".slider"), ends = box.querySelectorAll(".ends span");
    box.querySelector("output").textContent = pctText(el.value);
    ends[0].textContent = pctText(el.min);
    ends[1].textContent = pctText(el.max);
  }

  // markSeg lights the button of the value. A value the buttons do not offer (an RF or an AZ count
  // prefilled from the URL) gets a button of its own, so that it stays visible and clickable.
  function markSeg(seg, v) {
    var found = false;
    seg.querySelectorAll("button").forEach(function (b) {
      var on = (b.getAttribute("data-v") || b.getAttribute("data-lang")) === v;
      if (b.classList.contains("extra") && !on) { b.remove(); return; }
      b.classList.toggle("on", on);
      b.setAttribute("aria-pressed", on ? "true" : "false");
      found = found || on;
    });
    if (found || !seg.hasAttribute("data-path")) return;
    var b = document.createElement("button");
    b.type = "button";
    b.className = "extra on";
    b.setAttribute("data-v", v);
    b.setAttribute("aria-pressed", "true");
    b.textContent = (seg.getAttribute("data-label") || "{v}").replace("{v}", v);
    seg.appendChild(b);
  }

  // netFlags tells which options apply: a network option shows unchecked and disabled while its
  // prerequisite is off, and the choice comes back with it; Active Rack's own inputs show only
  // when it engages (a full copy per rack: AZs ≤ RF); workload fields follow the engine and the
  // indexes; each compression slider shows with its compression on, the wire ones in the
  // deployment they apply to.
  function netFlags() {
    var n = req.network, w = req.workload, rack = n.azs > 1 && n.rack_aware, active = rack && n.active_rack;
    var engaged = active && n.azs <= w.rf;
    return {
      az: n.mode === "az", region: n.mode === "region", rack: rack, active: active, local: rack && n.local_read,
      activeRack: engaged, coLocated: engaged && n.client_placement === "single",
      storageCompression: req.hypotheses.compression < 1,
      replicationCompression: n.mode === "az" && n.replication_compression,
      xdrCompression: n.mode === "region" && n.xdr_compression,
      memory: w.engine === "memory", device: w.engine === "device", sindex: w.sindex_entries > 0,
      onDevice: w.engine === "device" || w.persist, // records reach a drive: a shadow device can mirror it
      mixed: w.memory_share != null || w.device_share != null || w.writes_to_device != null || w.reads_from_device != null, // a placement of the records sent (Wellness, T25 to T27)
      readsDevice: w.reads_from_device != null ? w.reads_from_device > 0 : w.engine === "device" // reads read record blocks (T27)
    };
  }

  function setCheck(path, checked, disabled) {
    var el = document.querySelector('input[data-path="' + path + '"]');
    el.checked = checked;
    el.disabled = disabled;
  }

  function refreshDependents() {
    var f = netFlags();
    setCheck("network.rack_aware", f.rack, req.network.azs <= 1);
    setCheck("network.active_rack", f.active, !f.rack);
    setCheck("network.local_read", f.local, !f.rack);
    document.querySelectorAll("[data-when]").forEach(function (el) { el.hidden = !f[el.getAttribute("data-when")]; });
    bindRates(f.az ? "rates" : "region_rates");
    $("ratesNote").textContent = t(f.az ? "rates.az" : "rates.region", { date: ratesAsOf });
    $("whatif").hidden = sameHypotheses();
  }

  // bindRates points the rate inputs at the rates of the current mode: between AZs, or between
  // regions for XDR.
  function bindRates(map) {
    $("rateUnit").textContent = t(map === "rates" ? "rate.az" : "rate.region");
    document.querySelectorAll("#netTable input").forEach(function (el) {
      var path = "network." + map + "." + el.getAttribute("data-provider");
      if (el.getAttribute("data-path") === path) return;
      el.setAttribute("data-path", path);
      el.value = shown(el, getPath(req, path));
    });
  }

  // OUTSIDE are the hypotheses the Compression panel edits rather than the Hypotheses panel: the
  // what-if badge and "Default hypotheses" leave them alone.
  var OUTSIDE = { compression: true };

  function sameHypotheses() {
    var a = req.hypotheses, b = defaults.hypotheses;
    return Object.keys(b).every(function (k) {
      return OUTSIDE[k] || (typeof b[k] === "number" ? Math.abs(a[k] - b[k]) < 1e-9 : a[k] === b[k]);
    });
  }

  // The form's bounds apply as the server's would: an out-of-range value is clamped when stored.
  function clampTo(el, v) {
    if (el.min !== "" && v < +el.min) v = +el.min;
    if (el.max !== "" && v > +el.max) v = +el.max;
    return v;
  }

  document.addEventListener("input", function (e) {
    var el = e.target, path = el.getAttribute && el.getAttribute("data-path");
    if (!path || el.type === "checkbox" || el.tagName === "SELECT") return;
    var v = parseFloat(el.value);
    if (isNaN(v)) return; // keep the last valid value while the field is being edited
    setPath(req, path, read(el, clampTo(el, v) / scaleOf(el)));
    if (el.type === "range") labelRange(el);
    changed();
  });

  // Once a field is left, it shows the value in use: the clamped one, or the kept one when the
  // field was emptied.
  document.addEventListener("change", function (e) {
    var el = e.target, path = el.getAttribute && el.getAttribute("data-path");
    if (!path) return;
    if (el.type === "checkbox" || el.tagName === "SELECT") {
      setPath(req, path, el.tagName === "SELECT" ? el.value : el.checked);
      changed();
      return;
    }
    el.value = shown(el, getPath(req, path));
    if (el.type === "range") labelRange(el);
  });

  // The storage compression toggle sets the stored share of the records: off, the records keep
  // their size; on, the share its slider saves.
  $("storageCompression").addEventListener("change", function (e) {
    var slider = document.querySelector('input[data-path="hypotheses.compression"]');
    req.hypotheses.compression = e.target.checked ? read(slider, slider.value / scaleOf(slider)) : 1;
    fillForm();
    changed();
  });

  document.addEventListener("click", function (e) {
    var b = e.target.closest(".seg button");
    if (!b) return;
    if (b.hasAttribute("data-lang")) { setLang(b.getAttribute("data-lang")); return; }
    var seg = b.parentNode, v = b.getAttribute("data-v");
    setPath(req, seg.getAttribute("data-path"), seg.getAttribute("data-type") === "int" ? parseInt(v, 10) : v);
    markSeg(seg, v);
    changed();
  });

  function changed() {
    refreshDependents();
    polls = 0;
    schedule(150);
  }

  // ---- Server ----

  function schedule(delay) {
    clearTimeout(timer);
    clearTimeout(poll);
    timer = setTimeout(send, delay);
  }

  function post(url, body) {
    return fetch(url, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) })
      .then(function (r) {
        if (!r.ok) return r.text().then(function (text) { throw new Error(text || "HTTP " + r.status); });
        return r.status === 204 ? null : r.json();
      });
  }

  function send() {
    var id = ++seq, body = clone(req);
    body.rows = rows;
    body.auto = auto;
    body.draft = draft();
    post("/api/plan", body).then(function (resp) {
      if (id !== seq) return; // a newer request is on its way
      $("failure").hidden = true;
      last = resp;
      render(resp);
      if (resp.pending && polls < 20) {
        polls++;
        poll = setTimeout(send, 1200); // live prices are being looked up
      }
    }).catch(function (err) {
      if (id !== seq) return;
      showFailure(err);
    });
  }

  // ---- Rendering ----

  function notices(cls, list) {
    return list.map(function (text) { return '<div class="notice ' + cls + '">' + esc(text) + "</div>"; }).join("");
  }

  function render(r) {
    renderSizing(r);
    renderPlacement(r);
    renderNetwork(r);
    renderRows(r);
    renderPicks(r);
    // The inputs the server moved into their bounds, with what it used instead.
    $("clamps").innerHTML = notices("warn small", (r.clamps || []).map(clampText));
    $("pricesNote").textContent = pricesNote(r.pricing.basis, r.workload.shadow);
    $("notes").innerHTML = notices("warn small", texts(r.notes, r.note_messages));
    renderDraft(r);
  }

  // over tells whether a load passes a limit by more than the error of the arithmetic, as the fit
  // grades it (sizing.exceeds).
  function over(load, limit) { return load * (1 - tolerance) > limit; }

  function gauge(util, ceiling, load) {
    var cls = over(load, 1) ? "crit" : over(load, tight) ? "warn" : "";
    return '<div class="gauge ' + cls + '"><div style="width:' + Math.min(100, util * 100).toFixed(1) + '%"></div>' +
      '<span style="left:' + (ceiling * 100).toFixed(1) + '%" title="' + esc(t("gauge.ceiling", { pct: pct(ceiling) })) + '"></span></div>';
  }

  var PARTS = {
    storage: ["data", "flash_index", "flash_sindex"],
    ram: ["index", "sprigs", "sindex", "set_index", "data_ram"],
    iops: ["read_iops", "write_iops", "index_iops"]
  };

  // partsText lists what a demand is made of, when it has more than one part.
  function partsText(key, d) {
    var parts = (PARTS[key] || []).filter(function (p) { return d[p] > 0; });
    if (parts.length < 2) return "";
    return parts.map(function (p) { return t("kpi.part." + p) + " " + amount(key, d[p]); }).join(" · ");
  }

  function fitBadge(status) { return '<span class="badge ' + FIT[status] + '">' + esc(t("fit." + status)) + "</span>"; }

  function renderSizing(r) {
    var g = r.generic, h = r.hypotheses, w = r.workload, d = g.demand;
    $("nodes").textContent = g.nodes || "—";
    var b = $("binding");
    b.className = "badge " + (g.nodes ? "sev-info" : "sev-critical");
    b.textContent = g.nodes ? t("binding." + g.binding) : t("binding.none");
    $("explain").textContent = joined(g.explain, g.explain_messages);
    $("checks").innerHTML = notices("warn small", texts(g.checks, g.check_messages));
    var titles = {
      storage: t("kpi.storage"), ram: t(w.index_on === "flash" ? "kpi.ram_flash" : "kpi.ram"),
      cpu: t("kpi.cpu"), iops: t("kpi.iops")
    };
    $("kpis").innerHTML = RESOURCES.map(function (res) {
      var demand = d[res.key], ceiling = h[res.ceiling];
      if (!demand) {
        var why = res.key === "storage" && w.engine === "memory" ? t("kpi.none.storage") : res.key === "iops" ? t("kpi.none.iops") : t("kpi.none");
        return '<div class="kpi"><div class="l">' + esc(titles[res.key]) + '</div><div class="v">—</div><div class="n">' + esc(why) + "</div></div>";
      }
      var util = g.utilization[res.key] || 0, load = g.load[res.key] || 0, need = g.need[res.key];
      var parts = [res.key === "cpu" ? t("kpi.tps", { tps: count(d.tps) }) : partsText(res.key, d)];
      if (res.key === "storage" && d.flash_index > 0) parts.push(t("kpi.sprigs", { sprigs: d.sprigs_per_partition }));
      if (res.key === "storage" && d.data > 0 && w.device_share < 1) parts.push(t("kpi.device_share", { share: pctTenth(w.device_share) }));
      if (res.key === "ram" && d.data_ram > 0 && w.memory_share < 1) parts.push(t("kpi.memory_share", { share: pctTenth(w.memory_share) }));
      if ((res.key === "storage" && d.data > 0 || res.key === "ram" && d.data_ram > 0) && h.compression < 1) parts.push(t("kpi.compressed", { share: pct(h.compression) }));
      if (res.key === "iops" && d.write_iops > 0 && w.writes_to_device < 1) parts.push(t("kpi.writes_to_device", { share: pctTenth(w.writes_to_device) }));
      if (res.key === "iops" && d.blocks_per_read > 1) parts.push(t("kpi.blocks", { blocks: d.blocks_per_read }));
      if (res.key === "iops" && d.read_iops > 0 && w.reads_from_device < 1) parts.push(t("kpi.reads_from_device", { share: pctTenth(w.reads_from_device) }));
      if (res.key === "iops" && d.read_iops > 0 && w.reads_found < 1) parts.push(t("kpi.reads_found", { share: pctTenth(w.reads_found) }));
      parts = parts.filter(Boolean).join(" · ");
      var needed = need === undefined ? t("kpi.no_count") : need === 1 ? t("kpi.needed.one") : t("kpi.needed.many", { n: need });
      return '<div class="kpi"><div class="l">' + esc(titles[res.key]) + '</div><div class="v">' + amount(res.key, demand) + "</div>" +
        (parts ? '<div class="n">' + esc(parts) + "</div>" : "") +
        '<div class="n">' + esc(needed + " · " + t("kpi.usable", { amount: amount(res.key, g.usable[res.key]) })) + "</div>" +
        (g.nodes ? '<div class="use">' + gauge(util, ceiling, load) + '<div class="n">' + esc(t("kpi.used", { used: pct(util), ceiling: pct(ceiling) }) + (res.key === "ram" && d.data_ram > 0 ? t("kpi.records_fill") : "")) + "</div></div>" : "") +
        "</div>";
    }).join("");
    $("ceilingsHead").textContent = t("ceilings.head", { list: RESOURCES.map(function (res) { return t("resource." + res.key) + " " + pct(h[res.ceiling]); }).join(" · ") });
  }

  // renderPicks recalls, beside the count of generic nodes, the configuration recommended to each
  // provider: fewer or more nodes than the generic estimate, as its instance type is larger or
  // smaller, which the cost comparison details.
  function renderPicks(r) {
    var best = cheapest(r.rows);
    var picks = providers.map(function (p) {
      var row = r.rows.find(function (x) { return x.auto && x.provider === p.key; });
      if (!row) return "";
      var i = row.instance, fit = row.fit.status;
      return '<span class="pick"><span class="dot" style="background:' + esc(p.color) + '"></span> ' + esc(p.label) +
        " <strong>" + row.nodes + " × " + esc(i.name) + "</strong> " +
        '<span class="muted">' + esc(t("picks.spec", { vcpu: i.vcpu, ram: i.ram_gib, cost: usd(row.cost.total) })) + "</span>" +
        (fit !== "ok" ? " " + fitBadge(fit) : "") +
        (best && best.id === row.id ? ' <span class="badge sev-ok">' + esc(t("badge.lowest")) + "</span>" : "") + "</span>";
    }).filter(Boolean);
    $("picks").hidden = !picks.length;
    $("picks").innerHTML = picks.length ? '<span class="muted">' + t("picks.intro") + "</span>" + picks.join("") : "";
  }

  function renderPlacement(r) {
    var n = r.generic.nodes, s = r.settings, groups = [];
    if (!n) {
      $("racks").innerHTML = '<div class="muted small">' + esc(t("placement.none")) + "</div>";
      return;
    }
    if (s.mode === "region") {
      for (var k = 0; k < s.regions; k++) groups.push({ title: t("placement.region", { n: k + 1 }), nodes: n, first: 1 });
    } else {
      var first = 1;
      for (var i = 0; i < s.azs; i++) {
        var size = Math.floor(n / s.azs) + (i < n % s.azs ? 1 : 0), az = String.fromCharCode(97 + i); // a…l for the 12 AZs the server accepts
        var title = s.rack_aware ? t("placement.rack", { n: i + 1, az: az }) : s.azs > 1 ? t("placement.az_no_rack", { az: az }) : t("placement.single");
        groups.push({ title: title, nodes: size, first: first });
        first += size;
      }
    }
    $("racks").innerHTML = groups.map(function (gr) {
      var chips = "";
      if (gr.nodes > 48) {
        chips = '<span class="node">' + esc(t("placement.nodes", { n: gr.nodes })) + "</span>";
      } else {
        for (var j = 0; j < gr.nodes; j++) chips += '<span class="node">N' + String(gr.first + j).padStart(2, "0") + "</span>";
      }
      return '<div class="rack"><h4>' + esc(gr.title) + '</h4><div class="nodes">' + chips + "</div></div>";
    }).join("");
  }

  function buildNetTable() {
    $("netTable").querySelector("tbody").innerHTML = providers.map(function (p) {
      return '<tr data-provider="' + esc(p.key) + '"><td><span class="dot" style="background:' + esc(p.color) + '"></span> ' + esc(p.label) + "</td>" +
        '<td class="num" data-cell="gb"></td>' +
        '<td class="num"><input type="number" data-provider="' + esc(p.key) + '" data-path="network.rates.' + esc(p.key) + '" min="0" step="0.001" aria-label="' + esc(t("net.rate_aria", { provider: p.label })) + '"></td>' +
        '<td class="num" data-cell="cost"></td></tr>';
    }).join("");
  }

  function renderNetwork(r) {
    var n = r.network;
    $("netNote").textContent = joined(n.note, n.note_messages);
    $("netWarnings").innerHTML = n.warnings ? notices("warn", texts(n.warnings, n.warning_messages)) : "";
    providers.forEach(function (p) {
      var tr = $("netTable").querySelector('tr[data-provider="' + p.key + '"]');
      tr.querySelector('[data-cell="gb"]').textContent = n.monthly_gb.toLocaleString(LANGS[lang], { maximumFractionDigits: 1 });
      tr.querySelector('[data-cell="cost"]').textContent = usd(n.costs[p.key]);
    });
  }

  // completing lists the rows that complete a configuration, each with its kind, unless dismissed:
  // its comfortable alternative, its dense option (at least 3 nodes per rack, under a
  // recommendation that holds fewer than 2) and that option's own alternative.
  function completing(row) {
    var out = [];
    if (row.alternative && !hidden[row.alternative.id]) out.push({ row: row.alternative, kind: "alt" });
    if (row.dense && !hidden[row.dense.id]) out = out.concat([{ row: row.dense, kind: "dense" }], completing(row.dense));
    return out;
  }

  // family is a configuration and the rows that complete it.
  function family(row) { return [{ row: row, kind: "" }].concat(completing(row)); }

  // cheapest returns the configuration with the lowest monthly cost among those that fit comfortably.
  function cheapest(list) {
    var best = null;
    list.forEach(function (row) {
      family(row).forEach(function (c) {
        if (c.row.fit.status === "ok" && (!best || c.row.cost.total < best.cost.total)) best = c.row;
      });
    });
    return best;
  }

  // perRack returns the nodes the least filled rack of a configuration holds.
  function perRack(row) { return Math.floor(row.nodes / Math.max(1, last.layout.racks)); }

  function renderRows(r) {
    var active = document.activeElement;
    if (active && active.tagName === "INPUT" && $("rows").contains(active)) return; // after the edit
    var best = cheapest(r.rows), html = "";
    providers.forEach(function (p) {
      var list = r.rows.filter(function (row) { return row.provider === p.key; });
      if (!list.length) return;
      var low = cheapest(list);
      html += '<tr class="group"><td colspan="7"><span class="dot" style="background:' + esc(p.color) + '"></span><strong>' + esc(p.label) + "</strong> " +
        '<span class="muted small">' + esc((list.length > 1 ? t("group.count.many", { n: list.length }) : t("group.count.one")) +
        (low ? t("group.from", { cost: usd(low.cost.total) }) : "")) + "</span></td></tr>";
      list.forEach(function (row) {
        family(row).forEach(function (c) { html += rowHTML(c.row, p, c.kind, best); });
      });
    });
    $("rows").innerHTML = html || '<tr><td colspan="7" class="muted">' + esc(t("rows.none")) + "</td></tr>";
  }

  function priceSource(row, p) {
    if (row.price.basis === "commitment_1y") {
      var terms = row.instance.reserved_via === "savings-plan" ? t("price.terms.sp") : pricesTerms[p.key];
      return '<span class="nature" title="' + esc(t("price.commitment.title", { terms: terms, date: pricesAsOf })) + '">' + esc(t("price.commitment")) + "</span>";
    }
    if (row.price.source === "pending") return '<span class="nature"><span class="spinner"></span> ' + esc(t("price.pending")) + "</span>";
    var badge = row.price.source === "live"
      ? '<span class="nature live" title="' + esc(t("price.live.title", { region: row.region.id })) + '">' + esc(t("price.live")) + "</span>"
      : '<span class="nature" title="' + esc(t("price.reference.title", { date: pricesAsOf })) + '">' + esc(t("price.reference")) + "</span>";
    if (livePrices[p.key]) badge += ' <button class="btn icon" type="button" data-refresh="' + esc(row.id) + '" title="' + esc(t("price.refresh")) + '">↻</button>';
    return badge;
  }

  function badge(cls, text, title) {
    return ' <span class="badge ' + cls + '" title="' + esc(title) + '">' + esc(text) + "</span>";
  }

  // rowHTML draws a configuration; kind tells a row that completes another ("alt", "dense") from
  // one of its own ("").
  function rowHTML(row, p, kind, best) {
    var i = row.instance, h = last.hypotheses, isBest = best && best.id === row.id;
    var tags = (row.auto ? badge("sev-info", t("badge.recommended"), t("badge.recommended.title")) : "") +
      (kind === "alt" ? badge("sev-info", t("badge.alt"), t("badge.alt.title")) : "") +
      (kind === "dense" ? badge("sev-info", t("badge.dense", { n: perRack(row) }), t("badge.dense.title", { best: bestPerRack, min: minPerRack })) : "") +
      (isBest ? badge("sev-ok", t("badge.lowest"), t("badge.lowest.title")) : "");
    var usage = RESOURCES.map(function (res) {
      var u = row.fit.utilization[res.key], label = esc(t("resource." + res.key));
      if (u === undefined) return "<span>" + label + '</span><span></span><span class="pct">—</span>';
      return "<span>" + label + "</span>" + gauge(u, h[res.ceiling], row.fit.load[res.key]) + '<span class="pct">' + pct(u) + "</span>";
    }).join("");
    var c = row.cost, sh = row.shadow;
    var shadow = sh ? '<div class="small muted" title="' + esc(t("row.shadow.title", { label: sh.label, price: plain(sh.gib_month, 4), date: sh.as_of, iops: count(sh.iops), mbps: sh.mbps })) + '">' +
      esc(t("row.shadow", { cost: usd(c.shadow), volumes: sh.volumes, gib: count(sh.gib / sh.volumes), label: sh.label })) + "</div>" : "";
    return '<tr class="' + (kind ? "alt" : "") + (isBest ? " choice" : "") + '">' +
      "<td><strong>" + esc(i.name) + "</strong>" + tags +
      '<div class="small muted">' + esc(t("row.spec", { vcpu: i.vcpu, ram: i.ram_gib, drives: i.drives, gb: plain(i.drive_gb), iops: count(i.iops) }) + (i.arch === "arm64" ? t("row.arm64") : "")) + "</div>" +
      '<div class="small muted">' + esc(row.region.label) + "</div></td>" +
      '<td class="num"><input type="number" class="qty" min="1" step="1" value="' + row.nodes + '" data-row="' + esc(row.id) + '" aria-label="' + esc(t("row.nodes_aria")) + '"></td>' +
      "<td>" + fitBadge(row.fit.status) +
      '<div class="checks">' + texts(row.fit.checks, row.fit.messages).map(esc).join(" ") + "</div></td>" +
      '<td><div class="usage">' + usage + "</div></td>" +
      '<td class="num">' + usdExact(row.price.hourly, 3) + '<div class="small">' + priceSource(row, p) + "</div></td>" +
      '<td class="num"><div class="cost">' + usd(c.total) + "</div>" +
      '<div class="small muted">' + esc(t("row.compute", { cost: usd(c.compute) }) + (c.clusters > 1 ? t("row.clusters", { n: c.clusters }) : "")) + "</div>" +
      shadow +
      '<div class="small muted">' + esc(t("row.network", { cost: usd(c.network) })) + "</div>" +
      '<div class="small muted">' + esc(t("row.year", { cost: usd(c.total * 12) })) + "</div></td>" +
      '<td><button class="btn icon danger" type="button" data-remove="' + esc(row.id) + '" title="' + esc(t("row.remove")) + '">✕</button></td></tr>';
  }

  // draft is the configuration the add row composes, which the server sizes with the plan (T30).
  function draft() {
    return { provider: $("addProvider").value, region: $("addRegion").value, instance: $("addInstance").value };
  }

  // renderDraft proposes, in the Nodes field of the add row, the fewest nodes of the chosen type that
  // fit comfortably, as the recommendation counts them, else the fewest that hold the ceilings; the
  // generic count stands when no count of the type suits the workload. A count typed stays until
  // the type changes.
  function renderDraft(r) {
    var d = r.draft, name = d ? d.instance : $("addInstance").value, hint = "";
    if (d && d.nodes) {
      hint = t(d.status === "ok" ? "draft.ok" : "draft.holds", { n: d.nodes, type: name, pct: pct(tight) });
    } else if (d) {
      hint = t("draft.none", { type: name });
    }
    $("addNodesHint").textContent = hint;
    var n = d && d.nodes ? d.nodes : r.generic.nodes;
    if (!addNodesTouched && n) $("addNodes").value = n;
  }

  // ---- Configurations ----

  function findRow(id) {
    var found = null;
    (last ? last.rows : []).forEach(function (row) {
      family(row).forEach(function (c) { if (c.row.id === id) found = c.row; });
    });
    return found;
  }

  // parentOf returns the configuration a row completes: its id without the /alt and /dense parts.
  function parentOf(id) { return id.replace(/(\/(alt|dense))+$/, ""); }

  function manualRow(row, nodes) {
    return { id: "r" + nextId++, provider: row.provider, region: row.region.id, instance: row.instance.name, nodes: nodes };
  }

  // An edited recommendation, alternative or dense option becomes a configuration of its own, kept
  // as entered.
  function setNodes(id, value) {
    var row = findRow(id), nodes = Math.max(1, parseInt(value, 10) || 1);
    if (!row) return;
    if (row.auto) {
      auto = auto.filter(function (k) { return k !== row.provider; });
      rows.unshift(manualRow(row, nodes));
    } else if (id !== parentOf(id)) {
      hidden[id] = true;
      var at = rows.findIndex(function (r) { return r.id === parentOf(id); });
      rows.splice(at + 1, 0, manualRow(row, nodes));
    } else {
      rows.forEach(function (r) { if (r.id === id) r.nodes = nodes; });
    }
    schedule(0);
  }

  function removeRow(id) {
    var row = findRow(id);
    if (!row) return;
    if (row.auto) auto = auto.filter(function (k) { return k !== row.provider; });
    else if (id !== parentOf(id)) hidden[id] = true;
    else rows = rows.filter(function (r) { return r.id !== id; });
    schedule(0);
  }

  function refreshPrice(id) {
    var row = findRow(id);
    if (!row) return;
    post("/api/refresh", { provider: row.provider, region: row.region.id, instance: row.instance.name })
      .then(function () { polls = 0; schedule(0); })
      .catch(showFailure);
  }

  // A Nodes field leaves focus when its value is taken, so that the table shows the new answer.
  $("rows").addEventListener("change", function (e) {
    if (!e.target.classList.contains("qty")) return;
    e.target.blur();
    setNodes(e.target.getAttribute("data-row"), e.target.value);
  });
  $("rows").addEventListener("click", function (e) {
    var b = e.target.closest("button");
    if (!b) return;
    if (b.hasAttribute("data-remove")) removeRow(b.getAttribute("data-remove"));
    if (b.hasAttribute("data-refresh")) refreshPrice(b.getAttribute("data-refresh"));
  });
  // A qty edit skips rendering while the field has focus: catch up when it leaves.
  $("rows").addEventListener("focusout", function () { setTimeout(function () { if (last) renderRows(last); }, 0); });

  function options(list, value, label) {
    return list.map(function (x) { return '<option value="' + esc(value(x)) + '">' + esc(label(x)) + "</option>"; }).join("");
  }

  function addProvider() {
    return providers.find(function (x) { return x.key === $("addProvider").value; }) || providers[0];
  }

  // buildPricing adds one select per provider for the region of its recommendation; built again in
  // another language, it keeps the regions chosen.
  function buildPricing() {
    providers.forEach(function (p) {
      var path = "pricing.regions." + p.key, old = document.querySelector('select[data-path="' + path + '"]');
      var label = document.createElement("label"), sel = document.createElement("select");
      label.className = "f";
      label.innerHTML = '<span class="t"></span>';
      label.querySelector(".t").textContent = t("pricing.region", { provider: p.label });
      sel.setAttribute("data-path", path);
      sel.setAttribute("aria-label", t("pricing.region_aria", { provider: p.label }));
      sel.innerHTML = options(p.regions, function (r) { return r.id; }, function (r) { return r.label; });
      label.appendChild(sel);
      if (old) old.parentNode.replaceWith(label); else $("pricing").appendChild(label);
    });
  }

  function fillAddForm() {
    var p = addProvider(), region = $("addRegion").value;
    $("addProvider").innerHTML = options(providers, function (x) { return x.key; }, function (x) { return x.label; });
    $("addProvider").value = p.key;
    $("addRegion").innerHTML = options(p.regions, function (r) { return r.id; }, function (r) { return r.label; });
    $("addRegion").value = p.regions.some(function (r) { return r.id === region; }) ? region : p.default_region;
    fillInstances();
  }

  // fillInstances lists the types the region offers, one group per family, families and sizes from
  // the cheapest; the selected type stays when the new region offers it too.
  function fillInstances() {
    var region = $("addRegion").value, kept = $("addInstance").value, families = [], byFamily = {};
    addProvider().instances.forEach(function (i) {
      if (i.regions.indexOf(region) < 0) return;
      if (!byFamily[i.family]) { byFamily[i.family] = []; families.push(i.family); }
      byFamily[i.family].push(i);
    });
    $("addInstance").innerHTML = families.map(function (f) {
      return '<optgroup label="' + esc(f) + '">' + options(byFamily[f], function (i) { return i.name; }, function (i) {
        return t("instance.option", { name: i.name, vcpu: i.vcpu, ram: i.ram_gib, tb: num(i.drives * i.drive_gb / 1000, 1) }) + (i.arch === "arm64" ? t("instance.arm64") : "");
      }) + "</optgroup>";
    }).join("");
    $("addInstance").value = kept;
    if ($("addInstance").selectedIndex < 0) $("addInstance").selectedIndex = 0;
  }

  // A change of type asks the server for its count: a count typed for the previous type is dropped.
  function draftChanged() {
    addNodesTouched = false;
    schedule(0);
  }
  $("addProvider").addEventListener("change", function () { $("addRegion").value = ""; fillAddForm(); draftChanged(); });
  $("addRegion").addEventListener("change", function () { fillInstances(); draftChanged(); });
  $("addInstance").addEventListener("change", draftChanged);
  $("addNodes").addEventListener("input", function () { addNodesTouched = true; });
  $("addRow").addEventListener("click", function () {
    rows.push({
      id: "r" + nextId++, provider: $("addProvider").value, region: $("addRegion").value,
      instance: $("addInstance").value, nodes: Math.max(1, parseInt($("addNodes").value, 10) || 1)
    });
    schedule(0);
  });

  $("reset").addEventListener("click", function () {
    req = clone(defaults);
    rows = [];
    auto = defaults.auto.slice();
    hidden = {};
    addNodesTouched = false;
    document.querySelectorAll("input[type=range]").forEach(function (el) { el.value = el.defaultValue; }); // the storage slider too, off
    fillForm();
    changed();
  });
  $("resetHyp").addEventListener("click", function () {
    var kept = req.hypotheses;
    req.hypotheses = clone(defaults.hypotheses);
    Object.keys(OUTSIDE).forEach(function (k) { req.hypotheses[k] = kept[k]; });
    fillForm();
    changed();
  });

  // NULLABLE are the fields absent from the default form, which follow the engine until given: the
  // placement of the record bytes of a mixed cluster (T25).
  var NULLABLE = { "workload.memory_share": true, "workload.device_share": true, "workload.writes_to_device": true, "workload.reads_from_device": true };

  $("unmix").addEventListener("click", function () {
    req.workload.memory_share = null;
    req.workload.device_share = null;
    req.workload.writes_to_device = null;
    req.workload.reads_from_device = null;
    fillForm();
    changed();
  });

  // applyQuery prefills the form from the URL: one parameter per field, named by its path
  // (workload.objects=5e8, hypotheses.growth=0.2, network.azs=3), as Wellness links here; "source"
  // names where the values come from and "back" links back to it when the server finds it local
  // (localBack, passed as the page's data-back).
  function applyQuery() {
    var params = new URLSearchParams(window.location.search), applied = 0;
    params.forEach(function (value, key) {
      var cur = getPath(req, key);
      var nullable = NULLABLE[key];
      if (!nullable && (cur === undefined || cur === null || typeof cur === "object")) return;
      if (typeof cur === "number" || nullable) {
        var v = parseFloat(value);
        if (isNaN(v)) return;
        var seg = document.querySelector('.seg[data-path="' + key + '"]');
        if (seg && seg.getAttribute("data-type") === "int") v = Math.round(v); // the API wants whole counts
        setPath(req, key, v);
      } else if (typeof cur === "boolean") {
        setPath(req, key, value === "1" || value === "true");
      } else {
        setPath(req, key, value);
      }
      applied++;
    });
    if (!applied) return;
    prefill = { source: params.get("source") || "", applied: applied, back: document.body.getAttribute("data-back"), asked: !!params.get("back") };
    renderPrefilled();
  }

  // renderPrefilled says what the URL prefilled, in the current language.
  function renderPrefilled() {
    var note = $("prefilled");
    if (!prefill) return;
    var source = prefill.source || t("prefilled.source");
    note.textContent = prefill.applied > 1 ? t("prefilled.many", { source: source, n: prefill.applied }) : t("prefilled.one", { source: source });
    if (prefill.back) {
      var a = document.createElement("a");
      a.href = prefill.back;
      a.textContent = t("prefilled.back", { source: source });
      note.appendChild(a);
    } else if (prefill.asked) {
      note.appendChild(document.createTextNode(t("prefilled.no_back")));
    }
    note.hidden = false;
  }

  // pricesNote says which prices apply: one-year commitments are reference prices only; on demand,
  // this server reads some live and falls back on the reference otherwise; shadow volumes are
  // always at the reference.
  function pricesNote(basis, shadow) {
    var note;
    if (basis === "commitment_1y") {
      note = t("prices.commitment", { date: pricesAsOf, aws: pricesTerms.aws, azure: pricesTerms.azure, gcp: pricesTerms.gcp });
    } else {
      var live = providers.filter(function (p) { return livePrices[p.key]; }).map(function (p) { return p.label; });
      var reference = t("prices.reference", { date: pricesAsOf });
      note = !live.length ? t("prices.offline", { reference: reference }) : t("prices.live", { live: live.join(t("prices.and")), reference: reference });
    }
    if (shadow) {
      note += t("prices.shadow", { date: shadowAsOf, list: providers.map(function (p) { return t("prices.shadow.item", { provider: p.label, label: p.shadow.label, price: plain(p.shadow.gib_month, 4) }); }).join(", ") });
    }
    return note;
  }

  // ---- Help (T33) ----

  // helpPanel keeps the help open or closed from one visit to the next, closes it with its button
  // or Escape, and opens it at a panel's section from the panel's "?" button. The panel itself is a
  // details element: it opens and closes without this.
  function helpPanel() {
    var panel = $("help");
    try { panel.open = localStorage.getItem("sizer.help") === "open"; } catch (e) { /* no storage: closed */ }
    panel.addEventListener("toggle", function () {
      try { localStorage.setItem("sizer.help", panel.open ? "open" : "closed"); } catch (e) { /* not kept */ }
      if (panel.open) showHelp();
    });
    $("helpClose").addEventListener("click", function () { panel.open = false; });
    document.addEventListener("keydown", function (e) { if (e.key === "Escape" && panel.open) panel.open = false; });
    document.addEventListener("click", function (e) {
      var b = e.target.closest("[data-help-of]");
      if (!b) return;
      panel.open = true;
      showHelp(b.getAttribute("data-help-of"));
    });
    if (panel.open) showHelp();
  }

  // showHelp fills the panel with the help in the current language, fetched once per language, and
  // scrolls to a section when one is named.
  var helpTexts = {};
  function showHelp(section) {
    var l = lang, text = $("helpText");
    var ready = helpTexts[l] ? Promise.resolve(helpTexts[l]) : fetch("/static/help/" + l + ".html?v=" + version).then(function (r) {
      if (!r.ok) throw new Error("HTTP " + r.status);
      return r.text();
    }).then(function (html) { helpTexts[l] = html; return html; });
    ready.then(function (html) {
      if (text.getAttribute("data-lang") !== l) {
        text.innerHTML = html;
        text.setAttribute("data-lang", l);
      }
      var s = section && text.querySelector('[data-section="' + section + '"]');
      if (s) s.scrollIntoView({ block: "start" });
    }).catch(showFailure);
  }

  // ---- Start ----

  function getJSON(url) {
    return fetch(url).then(function (r) {
      if (!r.ok) throw new Error("HTTP " + r.status + " (" + url.split("?")[0] + ")");
      return r.json();
    });
  }

  var version = (document.querySelector('script[src*="app.js"]').src.split("?v=")[1] || "");
  Promise.all([getJSON("/api/defaults"), getJSON("/static/i18n/en.json?v=" + version), getJSON("/static/i18n/fr.json?v=" + version)]).then(function (loaded) {
    var d = loaded[0];
    dict.en = loaded[1];
    dict.fr = loaded[2];
    lang = chosenLang();
    applyStatic();
    helpPanel();
    defaults = d.request;
    delete defaults.rows;
    providers = d.providers;
    pricesAsOf = d.prices_as_of;
    ratesAsOf = d.rates_as_of || "";
    livePrices = d.live_prices || {};
    pricesTerms = d.prices_terms || {};
    shadowAsOf = d.shadow_as_of || "";
    tight = (d.thresholds && d.thresholds.tight) || tight;
    tolerance = (d.thresholds && d.thresholds.tolerance) || tolerance;
    minPerRack = (d.thresholds && d.thresholds.min_per_rack) || minPerRack;
    bestPerRack = (d.thresholds && d.thresholds.best_per_rack) || bestPerRack;
    req = clone(defaults);
    delete req.auto;
    auto = defaults.auto.slice();
    $("pricesNote").textContent = pricesNote(defaults.pricing.basis, defaults.workload.shadow);
    buildPricing();
    fillAddForm();
    buildNetTable();
    applyQuery();
    fillForm();
    send();
  }).catch(showFailure);
})();
