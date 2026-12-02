// Aerospike Sizer — the form drives /api/plan: every figure and explanation comes from the server.
(function () {
  "use strict";

  var RESOURCES = [
    { key: "storage", label: "Storage", ceiling: "storage_fill" },
    { key: "ram", label: "RAM", ceiling: "ram_fill" },
    { key: "cpu", label: "CPU", ceiling: "cpu_target" },
    { key: "iops", label: "IOPS", ceiling: "io_target" }
  ];
  var BINDINGS = {
    storage: "Storage-bound", ram: "RAM-bound", cpu: "CPU-bound", iops: "IOPS-bound",
    topology: "Topology floor (RF+1)", racks: "Rack balance"
  };
  var FIT = { ok: ["sev-ok", "OK"], tight: ["sev-warning", "Tight"], insufficient: ["sev-critical", "Insufficient"] };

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
  var seq = 0, timer = null, poll = null, polls = 0, nextId = 1, addNodesTouched = false;

  function $(id) { return document.getElementById(id); }
  function clone(o) { return JSON.parse(JSON.stringify(o)); }
  function esc(s) {
    return String(s).replace(/[&<>"']/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c];
    });
  }
  function getPath(o, path) { return path.split(".").reduce(function (v, k) { return v == null ? v : v[k]; }, o); }
  function setPath(o, path, value) {
    var keys = path.split("."), leaf = keys.pop();
    keys.reduce(function (v, k) { return v[k]; }, o)[leaf] = value;
  }

  function scaled(b, base, names) {
    var i = 0;
    while (Math.abs(b) >= base && i < names.length - 1) { b /= base; i++; }
    return i === 0 ? Math.round(b) + " " + names[0] : b.toFixed(2) + " " + names[i];
  }
  function si(b) { return scaled(b, 1000, ["B", "KB", "MB", "GB", "TB", "PB"]); }
  function iec(b) { return scaled(b, 1024, ["B", "KiB", "MiB", "GiB", "TiB", "PiB"]); }
  function count(n) { return Math.round(n).toLocaleString("en-US"); }
  function usd(n) { return "$" + Math.round(n).toLocaleString("en-US"); }
  function pct(f) { return Math.round(f * 100) + "%"; }
  function pctTenth(f) { return (f * 100).toFixed(1).replace(/\.0$/, "") + "%"; } // a measured share: 99.6%, not 100%
  function amount(key, v) {
    return key === "storage" ? si(v) : key === "ram" ? iec(v) : key === "cpu" ? v.toFixed(1) + " vCPU" : count(v);
  }

  function showFailure(err) {
    $("failure").textContent = "The sizer service did not answer: " + err.message;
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
    if (saved(el) && v >= 1) return;
    var value = shown(el, v);
    if (!el.hasAttribute("data-min")) { el.setAttribute("data-min", el.min); el.setAttribute("data-max", el.max); }
    el.min = Math.min(+el.getAttribute("data-min"), value);
    el.max = Math.max(+el.getAttribute("data-max"), value);
    el.value = value;
    labelRange(el);
  }

  function labelRange(el) {
    var box = el.closest(".slider"), ends = box.querySelectorAll(".ends span");
    box.querySelector("output").textContent = el.value + "%";
    ends[0].textContent = el.min + "%";
    ends[1].textContent = el.max + "%";
  }

  // markSeg lights the button of the value. A value the buttons do not offer (an RF or an AZ count
  // prefilled from the URL) gets a button of its own, so that it stays visible and clickable.
  function markSeg(seg, v) {
    var found = false;
    seg.querySelectorAll("button").forEach(function (b) {
      var on = b.getAttribute("data-v") === v;
      if (b.classList.contains("extra") && !on) { b.remove(); return; }
      b.classList.toggle("on", on);
      b.setAttribute("aria-pressed", on ? "true" : "false");
      found = found || on;
    });
    if (found) return;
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
    $("whatif").hidden = sameHypotheses();
  }

  // bindRates points the rate inputs at the rates of the current mode: between AZs, or between
  // regions for XDR.
  function bindRates(map) {
    $("rateUnit").textContent = map === "rates" ? "$/GB cross-AZ" : "$/GB cross-region";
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
        if (!r.ok) return r.text().then(function (t) { throw new Error(t || "HTTP " + r.status); });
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

  function render(r) {
    renderSizing(r);
    renderPlacement(r);
    renderNetwork(r);
    renderRows(r);
    renderPicks(r);
    // The inputs the server moved into their bounds, with what it used instead.
    $("clamps").innerHTML = (r.clamps || []).map(function (c) { return '<div class="notice warn small">' + esc(c.note) + "</div>"; }).join("");
    $("pricesNote").textContent = pricesNote(r.pricing.basis, r.workload.shadow);
    $("notes").innerHTML = r.notes.map(function (n) { return '<div class="notice warn small">' + esc(n) + "</div>"; }).join("");
    renderDraft(r);
  }

  // over tells whether a load passes a limit by more than the error of the arithmetic, as the fit
  // grades it (sizing.exceeds).
  function over(load, limit) { return load * (1 - tolerance) > limit; }

  function gauge(util, ceiling, load) {
    var cls = over(load, 1) ? "crit" : over(load, tight) ? "warn" : "";
    return '<div class="gauge ' + cls + '"><div style="width:' + Math.min(100, util * 100).toFixed(1) + '%"></div>' +
      '<span style="left:' + (ceiling * 100).toFixed(1) + '%" title="Ceiling ' + pct(ceiling) + '"></span></div>';
  }

  var PARTS = {
    storage: [["data", "records"], ["flash_index", "primary index on flash"], ["flash_sindex", "secondary indexes on flash"]],
    ram: [["index", "primary index"], ["sprigs", "sprigs of the flash index"], ["sindex", "secondary indexes"], ["set_index", "set indexes"], ["data_ram", "records"]],
    iops: [["read_iops", "record reads"], ["write_iops", "record writes with defrag"], ["index_iops", "flash index blocks"]]
  };

  // partsText lists what a demand is made of, when it has more than one part.
  function partsText(key, d) {
    var parts = (PARTS[key] || []).filter(function (p) { return d[p[0]] > 0; });
    if (parts.length < 2) return "";
    return parts.map(function (p) { return p[1] + " " + amount(key, d[p[0]]); }).join(" · ");
  }

  function renderSizing(r) {
    var g = r.generic, h = r.hypotheses, w = r.workload, d = g.demand;
    $("nodes").textContent = g.nodes || "—";
    var b = $("binding");
    b.className = "badge " + (g.nodes ? "sev-info" : "sev-critical");
    b.textContent = g.nodes ? BINDINGS[g.binding] : "No fit";
    $("explain").textContent = g.explain;
    $("checks").innerHTML = g.checks.map(function (c) { return '<div class="notice warn small">' + esc(c) + "</div>"; }).join("");
    var titles = {
      storage: "Storage to place", ram: w.index_on === "flash" ? "Memory (index on flash)" : "Memory",
      cpu: "CPU", iops: "Device IOPS"
    };
    $("kpis").innerHTML = RESOURCES.map(function (res) {
      var demand = d[res.key], ceiling = h[res.ceiling];
      if (!demand) {
        var why = res.key === "storage" && w.engine === "memory" ? "Nothing on device in memory mode" : res.key === "iops" ? "No device operation" : "No demand";
        return '<div class="kpi"><div class="l">' + titles[res.key] + '</div><div class="v">—</div><div class="n">' + why + "</div></div>";
      }
      var util = g.utilization[res.key] || 0, load = g.load[res.key] || 0, need = g.need[res.key];
      var parts = [res.key === "cpu" ? count(d.tps) + " transactions/s at the horizon" : partsText(res.key, d)];
      if (res.key === "storage" && d.flash_index > 0) parts.push("partition-tree-sprigs " + d.sprigs_per_partition);
      if (res.key === "storage" && d.data > 0 && w.device_share < 1) parts.push(pctTenth(w.device_share) + " of the record bytes on device");
      if (res.key === "ram" && d.data_ram > 0 && w.memory_share < 1) parts.push(pctTenth(w.memory_share) + " of the record bytes in memory");
      if ((res.key === "storage" && d.data > 0 || res.key === "ram" && d.data_ram > 0) && h.compression < 1) parts.push("records compressed to " + pct(h.compression) + " of their size");
      if (res.key === "iops" && d.write_iops > 0 && w.writes_to_device < 1) parts.push(pctTenth(w.writes_to_device) + " of the writes reach the device");
      if (res.key === "iops" && d.blocks_per_read > 1) parts.push(d.blocks_per_read + " blocks of 4 KiB per read");
      if (res.key === "iops" && d.read_iops > 0 && w.reads_from_device < 1) parts.push(pctTenth(w.reads_from_device) + " of the reads served from the device");
      if (res.key === "iops" && d.read_iops > 0 && w.reads_found < 1) parts.push(pctTenth(w.reads_found) + " of the reads find a record (the others read no record block)");
      parts = parts.filter(Boolean).join(" · ");
      var needed = need === undefined ? "no node count works" : need + " node" + (need === 1 ? "" : "s") + " needed";
      return '<div class="kpi"><div class="l">' + titles[res.key] + '</div><div class="v">' + amount(res.key, demand) + "</div>" +
        (parts ? '<div class="n">' + parts + "</div>" : "") +
        '<div class="n">' + needed + " · " + amount(res.key, g.usable[res.key]) + " usable per node</div>" +
        (g.nodes ? '<div class="use">' + gauge(util, ceiling, load) + '<div class="n">' + pct(util) + " used at peak · ceiling " + pct(ceiling) + (res.key === "ram" && d.data_ram > 0 ? " (records at the storage fill)" : "") + "</div></div>" : "") +
        "</div>";
    }).join("");
    $("ceilingsHead").textContent = "ceilings: " + RESOURCES.map(function (res) { return res.label + " " + pct(h[res.ceiling]); }).join(" · ");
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
        '<span class="muted">' + i.vcpu + " vCPU · " + i.ram_gib + " GiB · " + usd(row.cost.total) + "/month</span>" +
        (fit !== "ok" ? ' <span class="badge ' + FIT[fit][0] + '">' + FIT[fit][1] + "</span>" : "") +
        (best && best.id === row.id ? ' <span class="badge sev-ok">lowest cost</span>' : "") + "</span>";
    }).filter(Boolean);
    $("picks").hidden = !picks.length;
    $("picks").innerHTML = picks.length ? '<span class="muted">Recommended per provider, in the <a href="#compare">cost comparison</a>:</span>' + picks.join("") : "";
  }

  function renderPlacement(r) {
    var n = r.generic.nodes, s = r.settings, groups = [];
    if (!n) {
      $("racks").innerHTML = '<div class="muted small">No node count works with this generic node.</div>';
      return;
    }
    if (s.mode === "region") {
      for (var k = 0; k < s.regions; k++) groups.push({ title: "Region " + (k + 1) + " · full copy", nodes: n, first: 1 });
    } else {
      var first = 1;
      for (var i = 0; i < s.azs; i++) {
        var size = Math.floor(n / s.azs) + (i < n % s.azs ? 1 : 0), az = String.fromCharCode(97 + i); // a…l for the 12 AZs the server accepts
        var title = s.rack_aware ? "Rack " + (i + 1) + " · AZ " + az : s.azs > 1 ? "AZ " + az + " · no rack ID" : "AZ a";
        groups.push({ title: title, nodes: size, first: first });
        first += size;
      }
    }
    $("racks").innerHTML = groups.map(function (gr) {
      var chips = "";
      if (gr.nodes > 48) {
        chips = '<span class="node">' + gr.nodes + " nodes</span>";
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
        '<td class="num"><input type="number" data-provider="' + esc(p.key) + '" data-path="network.rates.' + esc(p.key) + '" min="0" step="0.001" aria-label="' + esc(p.label) + ' rate, $ per GB"></td>' +
        '<td class="num" data-cell="cost"></td></tr>';
    }).join("");
  }

  function renderNetwork(r) {
    var t = r.network;
    $("netNote").textContent = t.note;
    $("netWarnings").innerHTML = t.warnings ? t.warnings.map(function (w) { return '<div class="notice warn">' + esc(w) + "</div>"; }).join("") : "";
    providers.forEach(function (p) {
      var tr = $("netTable").querySelector('tr[data-provider="' + p.key + '"]');
      tr.querySelector('[data-cell="gb"]').textContent = t.monthly_gb.toLocaleString("en-US", { maximumFractionDigits: 1 });
      tr.querySelector('[data-cell="cost"]').textContent = usd(t.costs[p.key]);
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
        '<span class="muted small">' + list.length + " configuration" + (list.length > 1 ? "s" : "") +
        (low ? " · from " + usd(low.cost.total) + "/month" : "") + "</span></td></tr>";
      list.forEach(function (row) {
        family(row).forEach(function (c) { html += rowHTML(c.row, p, c.kind, best); });
      });
    });
    $("rows").innerHTML = html || '<tr><td colspan="7" class="muted">No configuration: add one below.</td></tr>';
  }

  function priceSource(row, p) {
    if (row.price.basis === "commitment_1y") {
      var terms = row.instance.reserved_via === "savings-plan" ? "EC2 Instance Savings Plan, 1 year, No Upfront" : pricesTerms[p.key];
      return '<span class="nature" title="1-year commitment list price in US East (' + esc(terms) + "), read on " + esc(pricesAsOf) + ': no live source publishes it">reference · 1 year</span>';
    }
    if (row.price.source === "pending") return '<span class="nature"><span class="spinner"></span> looking up</span>';
    var badge = row.price.source === "live"
      ? '<span class="nature live" title="Public on-demand price in ' + esc(row.region.id) + '">live</span>'
      : '<span class="nature" title="Reference on-demand list price in US East, read on ' + esc(pricesAsOf) + '">reference</span>';
    if (livePrices[p.key]) badge += ' <button class="btn icon" type="button" data-refresh="' + esc(row.id) + '" title="Look the price up again">↻</button>';
    return badge;
  }

  // rowHTML draws a configuration; kind tells a row that completes another ("alt", "dense") from
  // one of its own ("").
  function rowHTML(row, p, kind, best) {
    var i = row.instance, h = last.hypotheses, isBest = best && best.id === row.id;
    var tags = (row.auto ? ' <span class="badge sev-info" title="Lowest reference price on the selected basis among the types its region offers, plus 2 % per node, every load under 85 %; follows the form">recommended</span>' : "") +
      (kind === "alt" ? ' <span class="badge sev-info" title="Cheapest instance type that fits comfortably with as many nodes">comfortable alternative</span>' : "") +
      (kind === "dense" ? ' <span class="badge sev-info" title="Sized by the same rule with at least ' + bestPerRack + ' nodes per rack: at least ' + minPerRack + ' per rack are recommended, ideally ' + bestPerRack + ', so that losing a node takes a smaller share of the cluster; the recommendation holds fewer">' + perRack(row) + ' per rack</span>' : "") +
      (isBest ? ' <span class="badge sev-ok" title="Lowest monthly cost among the configurations that fit comfortably">lowest cost</span>' : "");
    var usage = RESOURCES.map(function (res) {
      var u = row.fit.utilization[res.key];
      if (u === undefined) return '<span>' + res.label + '</span><span></span><span class="pct">—</span>';
      return "<span>" + res.label + "</span>" + gauge(u, h[res.ceiling], row.fit.load[res.key]) + '<span class="pct">' + pct(u) + "</span>";
    }).join("");
    var c = row.cost, sh = row.shadow;
    var shadow = sh ? '<div class="small muted" title="One ' + esc(sh.label) + ' volume per drive, in whole GiB, at least as large as the drive, at the US East reference price of $' + sh.gib_month + ' per GiB-month read on ' + esc(sh.as_of) + '; the baseline performance it includes (' + count(sh.iops) + ' IOPS, ' + sh.mbps + ' MB/s) is not exceeded">shadow ' + usd(c.shadow) + " · " + sh.volumes + "×" + count(sh.gib / sh.volumes) + " GiB " + esc(sh.label) + "</div>" : "";
    return '<tr class="' + (kind ? "alt" : "") + (isBest ? " choice" : "") + '">' +
      "<td><strong>" + esc(i.name) + "</strong>" + tags +
      '<div class="small muted">' + i.vcpu + " vCPU · " + i.ram_gib + " GiB · " + i.drives + "×" + i.drive_gb + " GB NVMe · " + count(i.iops) + " IOPS" + (i.arch === "arm64" ? " · arm64" : "") + "</div>" +
      '<div class="small muted">' + esc(row.region.label) + "</div></td>" +
      '<td class="num"><input type="number" class="qty" min="1" step="1" value="' + row.nodes + '" data-row="' + esc(row.id) + '" aria-label="Nodes"></td>' +
      '<td><span class="badge ' + FIT[row.fit.status][0] + '">' + FIT[row.fit.status][1] + "</span>" +
      '<div class="checks">' + row.fit.checks.map(esc).join(" ") + "</div></td>" +
      '<td><div class="usage">' + usage + "</div></td>" +
      '<td class="num">$' + row.price.hourly.toFixed(3) + '<div class="small">' + priceSource(row, p) + "</div></td>" +
      '<td class="num"><div class="cost">' + usd(c.total) + "</div>" +
      '<div class="small muted">compute ' + usd(c.compute) + (c.clusters > 1 ? " (" + c.clusters + " clusters)" : "") + "</div>" +
      shadow +
      '<div class="small muted">network ' + usd(c.network) + "</div>" +
      '<div class="small muted">' + usd(c.total * 12) + "/year</div></td>" +
      '<td><button class="btn icon danger" type="button" data-remove="' + esc(row.id) + '" title="Remove">✕</button></td></tr>';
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
      hint = d.nodes + " × " + name + ": the fewest nodes of this type that " +
        (d.status === "ok" ? "keep every load under " + pct(tight) + "." : "hold the ceilings; no count keeps every load under " + pct(tight) + ".");
    } else if (d) {
      hint = "No node count of " + name + " suits this workload; the count of the generic node stands.";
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

  // buildPricing adds one select per provider for the region of its recommendation.
  function buildPricing() {
    providers.forEach(function (p) {
      var label = document.createElement("label"), sel = document.createElement("select");
      label.className = "f";
      label.textContent = p.label + " region";
      sel.setAttribute("data-path", "pricing.regions." + p.key);
      sel.setAttribute("aria-label", p.label + " region of the recommendation");
      sel.innerHTML = options(p.regions, function (r) { return r.id; }, function (r) { return r.label; });
      label.appendChild(sel);
      $("pricing").appendChild(label);
    });
  }

  function fillAddForm() {
    var p = addProvider();
    $("addRegion").innerHTML = options(p.regions, function (r) { return r.id; }, function (r) { return r.label; });
    $("addRegion").value = p.default_region;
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
        return i.name + " — " + i.vcpu + " vCPU, " + i.ram_gib + " GiB, " + (i.drives * i.drive_gb / 1000).toFixed(1) + " TB" + (i.arch === "arm64" ? ", arm64" : "");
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
  $("addProvider").addEventListener("change", function () { fillAddForm(); draftChanged(); });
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
    var source = params.get("source") || "the link", back = document.body.getAttribute("data-back"), note = $("prefilled");
    note.textContent = "Prefilled from " + source + ": " + applied + " value" + (applied > 1 ? "s" : "") + " of the form come from it. ";
    if (back) {
      var a = document.createElement("a");
      a.href = back;
      a.textContent = "Back to " + source;
      note.appendChild(a);
    } else if (params.get("back")) {
      note.appendChild(document.createTextNode("The page it links back to is not local: no link back."));
    }
    note.hidden = false;
  }

  // pricesNote says which prices apply: one-year commitments are reference prices only; on demand,
  // this server reads some live and falls back on the reference otherwise; shadow volumes are
  // always at the reference.
  function pricesNote(basis, shadow) {
    var note;
    if (basis === "commitment_1y") {
      note = "Prices: 1-year commitment list prices in US East read on " + pricesAsOf + ", whatever the region (AWS " + pricesTerms.aws +
        ", or EC2 Instance Savings Plan where AWS sells no reserved instance; Azure " + pricesTerms.azure + "; Google Cloud " + pricesTerms.gcp + "): no live source publishes them.";
    } else {
      var live = providers.filter(function (p) { return livePrices[p.key]; }).map(function (p) { return p.label; });
      var reference = "the reference on-demand list price in US East read on " + pricesAsOf;
      note = !live.length ? "Prices: " + reference + " applies to every configuration (live lookups are off on this server)."
        : "Prices: " + live.join(" and ") + " are read live for the chosen region (AWS price list, Azure Retail Prices API); otherwise, and for the other providers, " + reference + " applies.";
    }
    if (shadow) {
      note += " Shadow volumes: US East reference prices per GiB-month read on " + shadowAsOf + " (" +
        providers.map(function (p) { return p.label + " " + p.shadow.label + " $" + p.shadow.gib_month; }).join(", ") + "), whatever the region.";
    }
    return note;
  }

  // ---- Start ----

  fetch("/api/defaults").then(function (r) { return r.json(); }).then(function (d) {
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
    document.querySelectorAll(".ratesAsOf").forEach(function (el) { el.textContent = ratesAsOf; });
    $("addProvider").innerHTML = options(providers, function (p) { return p.key; }, function (p) { return p.label; });
    fillAddForm();
    buildNetTable();
    applyQuery();
    fillForm();
    send();
  }).catch(showFailure);
})();
