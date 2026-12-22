/* DOLE OSH Compliance Pack — the local interface.
 *
 * Every rule lives in the Go package behind /api. This file reads the answers
 * and draws them; it works nothing out for itself, so there is no second copy
 * of a threshold, a deadline or a DRAFT rule to drift out of step with the one
 * that is tested.
 *
 * Everything is built with createElement and textContent rather than innerHTML:
 * a worker's name, an accident account and a programme section are whatever the
 * operator typed, and they go into the page as text and never as markup.
 *
 * Every option is given an explicit value. A placeholder that submits its own
 * label text has already bitten this catalogue twice. */
(function () {
  "use strict";

  /* ---------- small helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
    if (message) box.scrollIntoView({ block: "nearest" });
  }

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  function option(select, value, label) {
    var node = el("option", null, label);
    node.value = value; // always explicit
    select.appendChild(node);
    return node;
  }

  function chip(kind, text) { return el("span", "chip " + kind, text); }

  function presenceChip(presence) {
    switch (presence) {
      case "recorded": return chip("recorded", "recorded");
      case "not-applicable": return chip("notapplicable", "not applicable");
      default: return chip("notrecorded", "not recorded");
    }
  }

  function row(tbody, cells) {
    var tr = el("tr");
    var heads = tbody.parentNode.tHead.rows[0].cells;
    cells.forEach(function (cell, i) {
      var td = el("td");
      td.dataset.label = heads[i].textContent;
      if (cell && cell.nodeType === 1) td.appendChild(cell);
      else if (cell && cell.says) { td.className = "says"; td.textContent = cell.says; }
      else td.textContent = cell === undefined || cell === null || cell === "" ? "—" : String(cell);
      tr.appendChild(td);
    });
    tbody.appendChild(tr);
    return tr;
  }

  function says(text) { return { says: text }; }

  function verdict(host, tone, label, headline, extra) {
    clear(host);
    var box = el("div", "verdict " + tone);
    box.appendChild(el("p", "k", label));
    box.appendChild(el("p", "v", headline));
    (extra || []).forEach(function (line) { box.appendChild(el("p", "sub", line)); });
    host.appendChild(box);
  }

  function basisList(host, basis) {
    clear(host);
    (basis && basis.rests ? basis.rests : []).forEach(function (line) {
      host.appendChild(el("li", null, line));
    });
    if (basis && basis.draft) {
      var stamp = el("li");
      stamp.appendChild(chip("draft", "DRAFT"));
      stamp.appendChild(document.createTextNode(" — at least one figure above is missing or unconfirmed, so this answer must not be filed or relied on."));
      host.appendChild(stamp);
    }
  }

  function dateOrDash(value) { return value ? value : "—"; }

  /* ---------- state the page keeps ---------- */

  var state = null;    // the last /api/state payload
  var tableRows = [];  // the requirement table being edited

  function asOf() { return byId("asof").value || undefined; }

  function scoped(path) {
    var day = asOf();
    if (!day) return path;
    return path + (path.indexOf("?") < 0 ? "?" : "&") + "asOf=" + encodeURIComponent(day);
  }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  var current = "stand";

  function show(name) {
    current = name;
    tabs.forEach(function (button) {
      var on = button.getAttribute("data-tab") === name;
      button.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + button.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
    draw();
  }

  tabs.forEach(function (button) {
    button.addEventListener("click", function () { show(button.getAttribute("data-tab")); });
  });

  /* ---------- where we stand ---------- */

  function drawStand() {
    return api("GET", scoped("/api/overview")).then(function (overview) {
      var tone = overview.gaps.length ? "unknown" : "ok";
      verdict(byId("stand-headline"), tone, "As of " + overview.asOf, overview.headline,
        [overview.headcount.says]);

      var gaps = byId("stand-gaps");
      clear(gaps);
      overview.gaps.forEach(function (gap) { gaps.appendChild(el("li", null, gap)); });
      byId("stand-nogaps").hidden = overview.gaps.length > 0;

      var host = byId("stand-rollups");
      clear(host);
      rollup(host, "Training", overview.training.tally, overview.training.says);
      rollup(host, "Hazard register", overview.hazards.tally, overview.hazards.says);
      rollup(host, "OSH programme sections", overview.programme.tally, overview.programme.says);

      var alerts = el("div", "r");
      alerts.appendChild(el("h4", null, "Dated obligations"));
      var nums = el("div", "nums");
      nums.appendChild(numBox(overview.alerts.unknown, "this tool cannot answer", true));
      nums.appendChild(numBox(overview.alerts.overdue, "overdue", overview.alerts.overdue > 0));
      nums.appendChild(numBox(overview.alerts.due, "coming up", false));
      alerts.appendChild(nums);
      alerts.appendChild(el("p", null, overview.alerts.headline));
      host.appendChild(alerts);

      drawDraftBar(overview);
    });
  }

  function numBox(value, label, warn) {
    var box = el("span", warn ? "gap" : null);
    box.appendChild(el("b", null, value));
    box.appendChild(document.createTextNode(label));
    return box;
  }

  function rollup(host, title, tally, text) {
    var card = el("div", "r");
    card.appendChild(el("h4", null, title));
    var nums = el("div", "nums");
    nums.appendChild(numBox(tally.recorded, "recorded", false));
    nums.appendChild(numBox(tally.notRecorded, "NOT recorded", tally.notRecorded > 0));
    nums.appendChild(numBox(tally.notApplicable, "not applicable", false));
    card.appendChild(nums);
    card.appendChild(el("p", null, text));
    host.appendChild(card);
  }

  function drawDraftBar(overview) {
    var bar = byId("draftbar");
    if (!overview.draft) { bar.hidden = true; return; }
    bar.hidden = false;
    byId("draft-head").textContent = "DRAFT — this tool is working from figures nobody has confirmed";
    var list = byId("draft-list");
    clear(list);
    overview.unconfirmed.forEach(function (item) {
      list.appendChild(el("li", null, item.says));
    });
    if (state && isOutdated("table", "")) list.appendChild(el("li", null, state.params.table.says));
    if (state && state.params.table && (!state.params.table.confirmed || state.params.table.bands.length === 0)) {
      list.appendChild(el("li", null, state.params.table.bands.length === 0
        ? "Requirement table: EMPTY. No worker-count threshold recorded, so this tool cannot say what is required."
        : "Requirement table: recorded but NOT CONFIRMED against the standard."));
    }
    if (state && state.establishment.riskClass && !state.establishment.riskConfirmed) {
      list.appendChild(el("li", null, "Risk classification: " + state.establishment.riskClass + ", NOT CONFIRMED against the standard's own list."));
    }
  }

  /* ---------- what's required ---------- */

  function drawRequired() {
    return api("GET", scoped("/api/requirements")).then(function (set) {
      var tone = set.basis.draft ? "draft" : (set.known ? "ok" : "unknown");
      if (!set.known) tone = "unknown";
      verdict(byId("req-headline"), tone, "As of " + set.asOf + " · " + set.headcount.active + " worker(s)", set.headline);

      var tbody = byId("req-table").querySelector("tbody");
      clear(tbody);
      set.shortfalls.forEach(function (item) {
        var tr = row(tbody, [item.what, item.required, item.onFile, item.short, says(item.says)]);
        if (item.short > 0) tr.className = "gap";
      });
      byId("req-table").hidden = set.shortfalls.length === 0;
      byId("req-empty").hidden = set.shortfalls.length > 0;
      byId("req-empty").textContent = set.known ? "" : "Nothing can be compared against a row that was never picked. Record your risk classification and your requirement table first.";

      var why = byId("req-why");
      clear(why);
      set.why.forEach(function (line) { why.appendChild(el("li", null, line)); });
      basisList(byId("req-basis"), set.basis);

      if (set.headcount.active > 0) byId("cross-from").value = set.headcount.active;
    });
  }

  byId("cross-run").addEventListener("click", function () {
    var from = byId("cross-from").value, to = byId("cross-to").value;
    api("GET", "/api/crossing?from=" + encodeURIComponent(from) + "&to=" + encodeURIComponent(to))
      .then(function (note) {
        var tone = note.basis.draft ? "unknown" : (note.changes ? "draft" : "ok");
        verdict(byId("cross-answer"), tone, from + " → " + to + " workers", note.says, note.detail);
      })
      .catch(fail);
  });

  /* ---------- workers ---------- */

  function drawPeople() {
    var tbody = byId("people-table").querySelector("tbody");
    clear(tbody);
    state.workers.forEach(function (worker) {
      var roles = [];
      if (worker.safetyOfficer) roles.push("safety officer");
      if (worker.firstAider) roles.push("first-aider");
      if (worker.committeeSeat) roles.push("committee: " + worker.committeeSeat);

      var medical = worker.medicalNotApplicable ? "not applicable" : dateOrDash(worker.lastMedicalOn);
      var buttons = el("span");
      var edit = el("button", "btn ghost", "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { loadWorker(worker); });
      var remove = el("button", "btn ghost", "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () {
        api("DELETE", "/api/worker?code=" + encodeURIComponent(worker.code))
          .then(reload).then(function () { flash("Worker " + worker.code + " removed. Any accident entry naming them stays in the ledger.", "ok"); })
          .catch(fail);
      });
      buttons.appendChild(edit);
      buttons.appendChild(remove);

      row(tbody, [worker.code, worker.name, worker.role, worker.area,
        dateOrDash(worker.hiredOn), dateOrDash(worker.leftOn), roles.join(", ") || "—", medical, buttons]);
    });
    byId("people-empty").hidden = state.workers.length > 0;
    byId("people-table").hidden = state.workers.length === 0;

    var list = byId("worker-codes");
    clear(list);
    state.workers.forEach(function (worker) { option(list, worker.code, worker.code); });

    return api("GET", scoped("/api/requirements")).then(function (set) {
      verdict(byId("head-says"), set.headcount.uncountable.length ? "unknown" : "ok",
        "Headcount on " + set.asOf, set.headcount.says);
    });
  }

  function loadWorker(worker) {
    byId("w-code").value = worker.code;
    byId("w-name").value = worker.name || "";
    byId("w-role").value = worker.role || "";
    byId("w-area").value = worker.area || "";
    byId("w-hired").value = worker.hiredOn || "";
    byId("w-left").value = worker.leftOn || "";
    byId("w-seat").value = worker.committeeSeat || "";
    byId("w-medical").value = worker.lastMedicalOn || "";
    byId("w-officer").checked = !!worker.safetyOfficer;
    byId("w-firstaider").checked = !!worker.firstAider;
    byId("w-medical-na").checked = !!worker.medicalNotApplicable;
    byId("w-medical-reason").value = worker.medicalNAReason || "";
    byId("w-code").scrollIntoView({ block: "center" });
  }

  byId("worker-reset").addEventListener("click", function () { byId("worker-form").reset(); });

  byId("worker-form").addEventListener("submit", function (event) {
    event.preventDefault();
    api("PUT", "/api/worker", {
      code: byId("w-code").value,
      name: byId("w-name").value,
      role: byId("w-role").value,
      area: byId("w-area").value,
      hiredOn: byId("w-hired").value,
      leftOn: byId("w-left").value,
      safetyOfficer: byId("w-officer").checked,
      firstAider: byId("w-firstaider").checked,
      committeeSeat: byId("w-seat").value,
      notApplicable: null,
      lastMedicalOn: byId("w-medical").value,
      medicalNotApplicable: byId("w-medical-na").checked,
      medicalNAReason: byId("w-medical-reason").value,
      note: ""
    }).then(function () {
      byId("worker-form").reset();
      return reload();
    }).then(function () { flash("Worker saved.", "ok"); }).catch(fail);
  });

  /* ---------- training ---------- */

  function drawTraining() {
    var tbody = byId("certs-table").querySelector("tbody");
    clear(tbody);
    state.certificates.forEach(function (cert) {
      var remove = el("button", "btn ghost", "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () {
        api("DELETE", "/api/certificate?workerCode=" + encodeURIComponent(cert.workerCode) +
          "&ref=" + encodeURIComponent(cert.ref) + "&tier=" + encodeURIComponent(cert.tier))
          .then(reload).then(function () { flash("Certificate removed.", "ok"); }).catch(fail);
      });
      row(tbody, ["", cert.workerCode, cert.tier, cert.ref, dateOrDash(cert.issuedOn),
        cert.noExpiry ? "none, recorded" : dateOrDash(cert.expiresOn), "", remove]);
    });
    byId("certs-empty").hidden = state.certificates.length > 0;
    byId("certs-table").hidden = state.certificates.length === 0;

    return api("GET", scoped("/api/training")).then(function (board) {
      var tone = board.tally.notRecorded > 0 || board.expired > 0 || board.expiryNotRecorded > 0 ? "unknown" : "ok";
      if (board.rows.length === 0) tone = "unknown";
      verdict(byId("training-headline"), tone, "As of " + board.asOf, board.says);

      var rows = byId("training-table").querySelector("tbody");
      clear(rows);
      board.rows.forEach(function (item) {
        var hours = item.cert ? says(item.cert.hoursSays) : "—";
        var tr = row(rows, [presenceChip(item.presence), item.workerCode + (item.workerName ? " · " + item.workerName : ""),
          item.tier, item.cert ? (item.cert.ref || "(no reference)") : "—", hours, says(item.says)]);
        if (item.presence === "not-recorded") tr.className = "gap";
      });
      byId("training-table").hidden = board.rows.length === 0;
      byId("training-empty").hidden = board.rows.length > 0;
      byId("training-empty").textContent = board.rows.length === 0 ? board.says : "";

      // Fill the certificate states in from the board's own view of them.
      var stateByRef = {};
      board.rows.forEach(function (item) {
        if (item.cert) stateByRef[item.cert.workerCode + "\n" + item.cert.ref + "\n" + item.cert.tier] = item.cert;
      });
      var bodyRows = byId("certs-table").querySelectorAll("tbody tr");
      for (var i = 0; i < bodyRows.length; i++) {
        var cert = state.certificates[i];
        var view = stateByRef[cert.workerCode + "\n" + cert.ref + "\n" + cert.tier];
        var cells = bodyRows[i].children;
        clear(cells[0]);
        clear(cells[6]);
        if (view) {
          cells[0].appendChild(chip(view.state.replace(/-/g, ""), view.state.replace(/-/g, " ")));
          cells[6].className = "says";
          cells[6].textContent = view.says;
          if (view.state === "expired" || view.state === "expiry-not-recorded") bodyRows[i].className = "gap";
        } else {
          cells[0].appendChild(chip("unknown", "not on a required tier"));
          cells[6].textContent = "This tier is not named in your requirement table, so this tool does not pair anybody against it. The certificate's own expiry is still watched on the Deadlines screen.";
          cells[6].className = "says";
        }
      }
    });
  }

  byId("cert-form").addEventListener("submit", function (event) {
    event.preventDefault();
    api("PUT", "/api/certificate", {
      ref: byId("c-ref").value,
      workerCode: byId("c-worker").value,
      tier: byId("c-tier").value,
      hours: Number(byId("c-hours").value) || 0,
      provider: byId("c-provider").value,
      issuedOn: byId("c-issued").value,
      expiresOn: byId("c-expires").value,
      noExpiry: byId("c-noexpiry").checked,
      noExpiryReason: byId("c-noexpiry-reason").value,
      note: ""
    }).then(function () {
      byId("cert-form").reset();
      return reload();
    }).then(function () { flash("Certificate saved.", "ok"); }).catch(fail);
  });

  /* ---------- hazard register ---------- */

  function drawHazards() {
    var clearBody = byId("clear-table").querySelector("tbody");
    clear(clearBody);
    state.clearAreas.forEach(function (area) {
      row(clearBody, [area.area, area.assessedOn, area.assessedBy, says(area.method)]);
    });
    byId("clear-empty").hidden = state.clearAreas.length > 0;
    byId("clear-table").hidden = state.clearAreas.length === 0;

    return api("GET", scoped("/api/hazards")).then(function (board) {
      var tone = board.tally.recorded > 0 && board.tally.notRecorded === 0 ? "ok" : "unknown";
      verdict(byId("hazard-headline"), tone, "As of " + board.asOf + " · " + board.headline, board.says);

      var tbody = byId("hazard-table").querySelector("tbody");
      clear(tbody);
      board.rows.forEach(function (item) {
        var remove = el("button", "btn ghost", "Remove");
        remove.type = "button";
        remove.addEventListener("click", function () {
          api("DELETE", "/api/hazard?ref=" + encodeURIComponent(item.ref))
            .then(reload).then(function () { flash("Hazard removed.", "ok"); }).catch(fail);
        });
        var edit = el("button", "btn ghost", "Edit");
        edit.type = "button";
        edit.addEventListener("click", function () { loadHazard(item); });
        var buttons = el("span");
        buttons.appendChild(edit);
        buttons.appendChild(remove);

        var tr = row(tbody, [presenceChip(item.presence), item.ref, item.area, item.hazard,
          item.score < 0 ? "not scored" : item.score,
          item.reviewDue ? item.reviewDue + (item.overdue > 0 ? " (overdue)" : "") : "—",
          says(item.says), buttons]);
        if (item.presence === "not-recorded" || item.overdue > 0) tr.className = "gap";
      });
      byId("hazard-table").hidden = board.rows.length === 0;
      byId("hazard-empty").hidden = board.rows.length > 0;
      byId("hazard-empty").textContent = board.rows.length === 0 ? board.says : "";
    });
  }

  function loadHazard(item) {
    byId("h-ref").value = item.ref || "";
    byId("h-area").value = item.area || "";
    byId("h-what").value = item.hazard || "";
    byId("h-assessed").value = item.assessedOn || "";
    byId("h-by").value = item.assessedBy || "";
    byId("h-likelihood").value = item.likelihood || 0;
    byId("h-severity").value = item.severity || 0;
    byId("h-controls").value = item.controls || "";
    byId("h-controls-na").checked = !!item.controlsNotApplicable;
    byId("h-controls-reason").value = item.controlsNAReason || "";
    byId("h-ref").scrollIntoView({ block: "center" });
  }

  byId("hazard-form").addEventListener("submit", function (event) {
    event.preventDefault();
    api("PUT", "/api/hazard", {
      ref: byId("h-ref").value,
      area: byId("h-area").value,
      hazard: byId("h-what").value,
      assessedOn: byId("h-assessed").value,
      assessedBy: byId("h-by").value,
      likelihood: Number(byId("h-likelihood").value) || 0,
      severity: Number(byId("h-severity").value) || 0,
      controls: byId("h-controls").value,
      controlsNotApplicable: byId("h-controls-na").checked,
      controlsNAReason: byId("h-controls-reason").value,
      closedOn: "",
      note: ""
    }).then(function () {
      byId("hazard-form").reset();
      return reload();
    }).then(function () { flash("Hazard saved.", "ok"); }).catch(fail);
  });

  byId("clear-form").addEventListener("submit", function (event) {
    event.preventDefault();
    api("PUT", "/api/clear-area", {
      area: byId("cl-area").value,
      assessedOn: byId("cl-on").value,
      assessedBy: byId("cl-by").value,
      method: byId("cl-method").value,
      note: ""
    }).then(function () {
      byId("clear-form").reset();
      return reload();
    }).then(function () { flash("Finding recorded.", "ok"); }).catch(fail);
  });

  /* ---------- the append-only ledger ---------- */

  function drawLedger() {
    return api("GET", "/api/ledger").then(function (ledger) {
      var accidents = byId("accidents-table").querySelector("tbody");
      clear(accidents);
      ledger.accidents.forEach(function (a) {
        row(accidents, [a.ref, a.occurredOn, a.workerCode, a.area, a.category, a.daysLost || "none recorded",
          a.reportedOn ? a.reportedOn + (a.reportRef ? " · " + a.reportRef : "") : "NOT RECORDED AS FILED"]);
      });
      byId("accidents-empty").hidden = ledger.accidents.length > 0;
      byId("accidents-table").hidden = ledger.accidents.length === 0;

      var meetings = byId("meetings-table").querySelector("tbody");
      clear(meetings);
      ledger.meetings.forEach(function (m) {
        row(meetings, [m.ref, m.heldOn, (m.present || []).join(" ") || "none recorded",
          m.minutesFiled ? "filed" : "NOT RECORDED", says(m.agenda)]);
      });
      byId("meetings-empty").hidden = ledger.meetings.length > 0;
      byId("meetings-table").hidden = ledger.meetings.length === 0;

      var entries = byId("entries-table").querySelector("tbody");
      clear(entries);
      ledger.entries.forEach(function (entry) {
        var eventDate = entry.accident ? entry.accident.occurredOn : (entry.meeting ? entry.meeting.heldOn : "");
        var ref = entry.accident ? entry.accident.ref : (entry.meeting ? entry.meeting.ref : "");
        var superseded = ledger.superseded[String(entry.seq)];
        var stateCell = el("span");
        if (superseded) stateCell.appendChild(chip("notrecorded", "superseded by #" + superseded));
        else if (entry.withdrawn) stateCell.appendChild(chip("notapplicable", "withdrawal"));
        else stateCell.appendChild(chip("recorded", "stands"));
        if (entry.supersedes) {
          stateCell.appendChild(document.createTextNode(" "));
          stateCell.appendChild(chip("unknown", "corrects #" + entry.supersedes));
        }
        var tr = row(entries, [entry.seq, entry.kind, entry.recordedAt, eventDate, ref, stateCell, says(entry.reason)]);
        if (superseded) tr.className = "superseded";
      });
      byId("entries-empty").hidden = ledger.entries.length > 0;
      byId("entries-table").hidden = ledger.entries.length === 0;
    });
  }

  function syncEntryForm() {
    var kind = byId("e-kind").value;
    byId("e-accident").hidden = kind !== "accident";
    byId("e-meeting").hidden = kind !== "meeting";
    byId("e-reason-field").hidden = Number(byId("e-supersedes").value) === 0;
  }
  byId("e-kind").addEventListener("change", syncEntryForm);
  byId("e-supersedes").addEventListener("input", syncEntryForm);

  byId("entry-form").addEventListener("submit", function (event) {
    event.preventDefault();
    var kind = byId("e-kind").value;
    var body = {
      kind: kind,
      supersedes: Number(byId("e-supersedes").value) || 0,
      withdrawn: byId("e-withdrawn").checked,
      reason: byId("e-reason").value,
      recordedBy: byId("e-by").value,
      accident: null,
      meeting: null
    };
    if (kind === "accident") {
      body.accident = {
        ref: byId("a-ref").value,
        occurredOn: byId("a-occurred").value,
        workerCode: byId("a-worker").value,
        area: byId("a-area").value,
        category: byId("a-category").value,
        account: byId("a-account").value,
        daysLost: Number(byId("a-dayslost").value) || 0,
        reportedOn: byId("a-reported").value,
        reportRef: byId("a-reportref").value,
        note: ""
      };
    } else {
      body.meeting = {
        ref: byId("m-ref").value,
        heldOn: byId("m-held").value,
        present: byId("m-present").value.split(/\s+/).filter(Boolean),
        agenda: byId("m-agenda").value,
        minutes: byId("m-minutes").value,
        minutesFiled: byId("m-filed").checked,
        note: ""
      };
    }
    api("POST", "/api/entry", body).then(function (entry) {
      byId("entry-form").reset();
      syncEntryForm();
      return reload().then(function () {
        flash("Appended as entry #" + entry.seq + ", recorded at " + entry.recordedAt + ". It cannot be edited or deleted; a correction is a new entry naming this one.", "ok");
      });
    }).catch(fail);
  });

  /* ---------- deadlines ---------- */

  function drawDeadlines() {
    var annual = byId("annual-table").querySelector("tbody");
    clear(annual);
    var years = Object.keys(state.annualFilings).sort().reverse();
    years.forEach(function (year) { row(annual, [year, state.annualFilings[year]]); });
    byId("annual-empty").hidden = years.length > 0;
    byId("annual-table").hidden = years.length === 0;

    return api("GET", scoped("/api/alerts")).then(function (board) {
      var tone = board.unknown > 0 ? "unknown" : (board.overdue > 0 ? "bad" : "ok");
      verdict(byId("alerts-headline"), tone, "As of " + board.asOf, board.headline);

      var counts = byId("alerts-counts");
      clear(counts);
      [[board.unknown, "cannot answer", "warn"], [board.overdue, "overdue", "bad"],
       [board.due, "coming up", "ok"], [board.done, "recorded done", "grey"],
       [board.notApplicable, "not applicable", "grey"], [board.draft, "stamped DRAFT", "warn"]]
        .forEach(function (triple) {
          var box = el("div", "c " + triple[2]);
          box.appendChild(el("div", "n", triple[0]));
          box.appendChild(el("div", "l", triple[1]));
          counts.appendChild(box);
        });

      var tbody = byId("alerts-table").querySelector("tbody");
      clear(tbody);
      board.alerts.forEach(function (alert) {
        var level = el("span");
        level.appendChild(chip(alert.level === "not-applicable" ? "notapplicable" : alert.level,
          alert.level === "unknown" ? "cannot answer" : alert.level.replace(/-/g, " ")));
        if (alert.basis && alert.basis.draft) level.appendChild(chip("draft", "DRAFT"));
        var tr = row(tbody, [level, alert.what, alert.ref, dateOrDash(alert.from), dateOrDash(alert.due),
          alert.level === "unknown" ? "—" : alert.days, says(alert.says)]);
        if (alert.level === "unknown" || alert.level === "overdue") tr.className = "gap";
      });
    });
  }

  byId("annual-form").addEventListener("submit", function (event) {
    event.preventDefault();
    api("PUT", "/api/annual", { year: Number(byId("an-year").value), filedOn: byId("an-filed").value })
      .then(function () { return reload(); })
      .then(function () { flash("Recorded.", "ok"); })
      .catch(fail);
  });

  /* ---------- the OSH programme template ---------- */

  function drawProgramme() {
    byId("programme-banner").textContent = state.banner;
    byId("cshp-note").textContent = state.cshpNote;
    byId("es-name").value = state.establishment.name || "";
    byId("es-address").value = state.establishment.address || "";
    byId("es-risk-source").value = state.establishment.riskSource || "";
    byId("es-risk-confirmed").checked = !!state.establishment.riskConfirmed;

    var host = byId("sections");
    clear(host);
    state.programme.sections.forEach(function (section) { host.appendChild(sectionEditor(section)); });

    return api("GET", scoped("/api/overview")).then(function (overview) {
      var status = overview.programme;
      verdict(byId("programme-status"), status.ready ? "ok" : "unknown", status.headline, status.says);
    });
  }

  function sectionEditor(section) {
    var card = el("div", "section-edit");
    var head = el("h4", null, section.heading);
    head.appendChild(chip(section.notApplicable ? "notapplicable" : (section.sourced && !isOutdated("section", section.key) ? "recorded" : "notrecorded"), section.notApplicable ? "NOT APPLICABLE" : (isOutdated("section", section.key) ? "CHECK AGAIN" : (section.sourced ? "SOURCED" : "UNVERIFIED"))));
    if (section.custom) head.appendChild(chip("notapplicable", "your own section"));
    card.appendChild(head);
    if (section.guidance) card.appendChild(el("p", "guide", "What this tool suggests it covers — a prompt from this tool, not a requirement from the standard: " + section.guidance));

    var text = el("textarea");
    text.value = section.content || "";
    text.setAttribute("aria-label", section.heading);
    card.appendChild(text);

    var grid = el("div", "row2");
    var sourceField = el("div", "field");
    var sourceLabel = el("label", null, "Which provision you checked this against");
    sourceField.appendChild(sourceLabel);
    var sourceWrap = el("div", "inp");
    var source = el("input");
    source.value = section.source || "";
    source.maxLength = 2000;
    source.setAttribute("aria-label", "Which provision you checked this against: " + section.heading);
    sourceWrap.appendChild(source);
    sourceField.appendChild(sourceWrap);
    grid.appendChild(sourceField);

    var naField = el("div", "field");
    var naLabel = el("label", null, "Or record it as not applicable");
    naField.appendChild(naLabel);
    var naWrap = el("div", "inp");
    var naReason = el("input");
    naReason.value = section.naReason || "";
    naReason.maxLength = 2000;
    naReason.placeholder = "Why it does not apply to this establishment";
    naReason.setAttribute("aria-label", "Why it does not apply: " + section.heading);
    naWrap.appendChild(naReason);
    naField.appendChild(naWrap);
    grid.appendChild(naField);
    card.appendChild(grid);

    var sourcedBox = el("label", "check");
    var sourced = el("input");
    sourced.type = "checkbox";
    sourced.checked = !!section.sourced;
    sourcedBox.appendChild(sourced);
    sourcedBox.appendChild(document.createTextNode(" I have checked this section against the provision named above"));
    card.appendChild(sourcedBox);

    var naBox = el("label", "check");
    var na = el("input");
    na.type = "checkbox";
    na.checked = !!section.notApplicable;
    naBox.appendChild(na);
    naBox.appendChild(document.createTextNode(" This section does not apply to this establishment"));
    card.appendChild(naBox);

    var buttons = el("div", "btnrow");
    var save = el("button", "btn primary", "Save this section");
    save.type = "button";
    save.addEventListener("click", function () {
      api("PUT", "/api/section", {
        key: section.key,
        heading: section.heading,
        guidance: section.guidance || "",
        content: text.value,
        sourced: sourced.checked,
        source: source.value,
        notApplicable: na.checked,
        naReason: naReason.value,
        custom: !!section.custom
      }).then(reload).then(function () { flash("Section saved.", "ok"); }).catch(fail);
    });
    buttons.appendChild(save);
    if (section.custom) {
      var remove = el("button", "btn ghost", "Remove this section");
      remove.type = "button";
      remove.addEventListener("click", function () {
        api("DELETE", "/api/section?key=" + encodeURIComponent(section.key))
          .then(reload).then(function () { flash("Section removed.", "ok"); }).catch(fail);
      });
      buttons.appendChild(remove);
    }
    card.appendChild(buttons);
    return card;
  }

  byId("estab-form").addEventListener("submit", function (event) {
    event.preventDefault();
    api("PUT", "/api/establishment", {
      name: byId("es-name").value,
      address: byId("es-address").value,
      riskClass: byId("risk-class").value,
      riskSource: byId("es-risk-source").value,
      riskConfirmed: byId("es-risk-confirmed").checked,
      note: ""
    }).then(reload).then(function () { flash("Establishment saved.", "ok"); }).catch(fail);
  });

  byId("section-add").addEventListener("submit", function (event) {
    event.preventDefault();
    api("PUT", "/api/section", {
      key: byId("sec-key").value.trim().replace(/\s+/g, "-").toLowerCase(),
      heading: byId("sec-heading").value,
      guidance: "",
      content: "",
      sourced: false,
      source: "",
      notApplicable: false,
      naReason: "",
      custom: true
    }).then(function () {
      byId("section-add").reset();
      return reload();
    }).then(function () { flash("Section added.", "ok"); }).catch(fail);
  });

  /* ---------- figures and thresholds ---------- */

  function drawFigures() {
    var host = byId("figures");
    clear(host);
    state.params.items.forEach(function (item) { host.appendChild(figureEditor(item)); });

    tableRows = state.params.table.bands.map(function (band) { return Object.assign({}, band); });
    byId("table-source").value = state.params.table.source || "";
    byId("table-by").value = state.params.table.confirmedBy || "";
    byId("table-confirmed").checked = !!state.params.table.confirmed;
    drawTableEditor();
    return Promise.resolve();
  }

  function figureEditor(item) {
    var card = el("div", "figure");
    var recorded = item.unit === "choice" ? !!item.choice : item.value > 0;
    var head = el("h4", null, item.label);
    head.appendChild(chip(item.confirmed && !item.outdated ? "recorded" : (item.statutory ? "notrecorded" : "notapplicable"),
      item.outdated ? "CHECK AGAIN" : item.confirmed ? "confirmed" : (item.statutory ? (recorded ? "UNCONFIRMED" : "NOT RECORDED") : "this tool's own")));
    card.appendChild(head);
    card.appendChild(el("p", "why", item.why));

    var grid = el("div", "grid");

    var valueField = el("div", "field");
    valueField.appendChild(el("label", null, item.unit === "choice" ? "Which" : "Figure (" + item.unit + ")"));
    var valueWrap = el("div", "inp");
    var input;
    if (item.unit === "choice") {
      input = el("select");
      option(input, "", "— not recorded —");
      (item.choices || []).forEach(function (choice) { option(input, choice, choice); });
      input.value = item.choice || "";
    } else {
      input = el("input");
      input.type = "number";
      input.min = "0";
      input.max = "10000";
      input.step = "1";
      input.value = item.value || 0;
    }
    input.setAttribute("aria-label", item.label);
    valueWrap.appendChild(input);
    valueField.appendChild(valueWrap);
    grid.appendChild(valueField);

    var sourceField = el("div", "field");
    sourceField.appendChild(el("label", null, "Where you read it"));
    var sourceWrap = el("div", "inp");
    var source = el("input");
    source.value = item.source || "";
    source.maxLength = 2000;
    source.placeholder = item.statutory ? "e.g. DO 252-25, my printed copy from the regional office, page 9" : "";
    source.setAttribute("aria-label", "Where you read it: " + item.label);
    sourceWrap.appendChild(source);
    sourceField.appendChild(sourceWrap);
    grid.appendChild(sourceField);

    var byField = el("div", "field");
    byField.appendChild(el("label", null, "Confirmed by"));
    var byWrap = el("div", "inp");
    var by = el("input");
    by.value = item.confirmedBy || "";
    by.maxLength = 200;
    by.setAttribute("aria-label", "Confirmed by: " + item.label);
    byWrap.appendChild(by);
    byField.appendChild(byWrap);
    grid.appendChild(byField);

    var actions = el("div", "field");
    actions.appendChild(el("label", null, " "));
    var save = el("button", "btn primary", "Save");
    save.type = "button";
    var confirmed = el("input");
    confirmed.type = "checkbox";
    confirmed.checked = !!item.confirmed;
    save.addEventListener("click", function () {
      api("PUT", "/api/param", {
        key: item.key,
        value: item.unit === "choice" ? 0 : (Number(input.value) || 0),
        choice: item.unit === "choice" ? input.value : "",
        source: source.value,
        confirmed: confirmed.checked,
        confirmedBy: by.value
      }).then(reload).then(function () { flash(item.label + " saved.", "ok"); }).catch(fail);
    });
    actions.appendChild(save);
    grid.appendChild(actions);
    card.appendChild(grid);

    if (item.statutory) {
      var box = el("label", "check");
      box.appendChild(confirmed);
      box.appendChild(document.createTextNode(" I have confirmed this figure against my own copy of the standard"));
      card.appendChild(box);
    } else {
      confirmed.checked = false;
    }
    card.appendChild(el("p", "why", item.says));
    return card;
  }

  function drawTableEditor() {
    var tbody = byId("table-editor").querySelector("tbody");
    clear(tbody);
    tableRows.forEach(function (band, index) {
      var tr = el("tr");
      [["minWorkers", "number"], ["maxWorkers", "number"], ["riskClass", "select"],
       ["safetyOfficers", "number"], ["firstAiders", "number"], ["committeeMembers", "number"],
       ["trainingTier", "text"], ["note", "text"]].forEach(function (pair) {
        var td = el("td");
        var field;
        if (pair[1] === "select") {
          field = el("select");
          option(field, "", "any");
          (state.riskClasses || []).forEach(function (cls) { option(field, cls, cls); });
          field.value = band.riskClass || "";
        } else {
          field = el("input");
          field.type = pair[1];
          if (pair[1] === "number") { field.min = "0"; field.step = "1"; field.max = "10000"; }
          else field.maxLength = 2000;
          field.value = band[pair[0]] === undefined || band[pair[0]] === null ? "" : band[pair[0]];
        }
        field.addEventListener("input", function () {
          tableRows[index][pair[0]] = pair[1] === "number" ? (Number(field.value) || 0) : field.value;
        });
        field.addEventListener("change", function () {
          tableRows[index][pair[0]] = pair[1] === "number" ? (Number(field.value) || 0) : field.value;
        });
        field.setAttribute("aria-label", pair[0] + ", row " + (index + 1));
        td.appendChild(field);
        tr.appendChild(td);
      });
      var td = el("td");
      var remove = el("button", "btn ghost", "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () {
        tableRows.splice(index, 1);
        drawTableEditor();
      });
      td.appendChild(remove);
      tr.appendChild(td);
      tbody.appendChild(tr);
    });
    byId("table-editor").hidden = tableRows.length === 0;
  }

  byId("table-add").addEventListener("click", function () {
    tableRows.push({ minWorkers: 1, maxWorkers: 0, riskClass: "", safetyOfficers: 0, firstAiders: 0, committeeMembers: 0, trainingTier: "", note: "" });
    drawTableEditor();
  });

  byId("table-save").addEventListener("click", function () {
    api("PUT", "/api/table", {
      bands: tableRows,
      source: byId("table-source").value,
      confirmed: byId("table-confirmed").checked,
      confirmedBy: byId("table-by").value
    }).then(reload).then(function () { flash("Requirement table saved.", "ok"); }).catch(fail);
  });

  /* ---------- read from the replaced department order ---------- */

  function isOutdated(kind, key) {
    return state.outdated.some(function (item) { return item.kind === kind && item.key === key; });
  }

  /* DO 252-25 replaced DO 198-18 on 16 May 2025. This tool does not know which
     figures changed, so it lists what was confirmed against the old order and
     changes nothing until somebody has looked. */
  function drawOutdated() {
    var bar = byId("outdated");
    clear(bar);
    bar.hidden = state.outdated.length === 0;
    if (bar.hidden) return;
    bar.appendChild(el("p", "d-head", "Check again: read from rules that have been replaced"));
    bar.appendChild(el("p", null, "DO 252-25 replaced DO 198-18 on 16 May 2025. This tool still pointed you to DO 198-18 until 22 December 2026. " +
      "What you saved below is unchanged, but answers that rest on it are marked DRAFT until you check it against DO 252-25. " +
      "If it is the same there, press the button. If it is different, type the new one in on its own screen; accidents before 16 May 2025 keep the old filing window."));
    var list = el("ul", "d-list");
    state.outdated.forEach(function (item) {
      var line = el("li", null, item.what + " (you read it in: " + (item.source || "not written down") + ")");
      var button = el("button", "btn ghost", "I checked DO 252-25: it is the same");
      button.type = "button";
      button.setAttribute("aria-label", "I checked DO 252-25 and this is the same: " + item.what);
      button.addEventListener("click", function () {
        api("POST", "/api/check-again", { kind: item.kind, key: item.key }).then(reload)
          .then(function () { flash("Recorded as checked against DO 252-25: " + item.what + ".", "ok"); }).catch(fail);
      });
      line.appendChild(button);
      list.appendChild(line);
    });
    bar.appendChild(list);
  }

  /* ---------- wiring ---------- */

  function draw() {
    var drawers = {
      stand: drawStand, required: drawRequired, people: drawPeople, training: drawTraining,
      hazards: drawHazards, ledger: drawLedger, deadlines: drawDeadlines,
      programme: drawProgramme, figures: drawFigures
    };
    var drawer = drawers[current];
    if (!drawer) return Promise.resolve();
    return drawer().catch(fail);
  }

  function reload() {
    return api("GET", "/api/state").then(function (payload) {
      state = payload;
      byId("data-file").textContent = payload.dataFile;
      byId("data-file-foot").textContent = payload.dataFile;
      byId("acts").textContent = payload.acts.join(" and ");
      drawOutdated();
      if (!byId("asof").value) byId("asof").value = payload.today;
      if (!byId("an-year").value) byId("an-year").value = Number(payload.today.slice(0, 4)) - 1;

      var risk = byId("risk-class");
      if (risk.options.length <= 1) {
        payload.riskClasses.forEach(function (cls) { option(risk, cls, cls + " risk"); });
      }
      risk.value = payload.establishment.riskClass || "";

      var category = byId("a-category");
      if (category.options.length === 0) {
        payload.categories.forEach(function (name) { option(category, name, name); });
      }
      return draw();
    });
  }

  byId("asof").addEventListener("change", function () { draw().catch(fail); });

  byId("risk-class").addEventListener("change", function () {
    api("PUT", "/api/establishment", {
      name: state.establishment.name,
      address: state.establishment.address,
      riskClass: byId("risk-class").value,
      riskSource: state.establishment.riskSource,
      // Changing the classification un-confirms it: a classification confirmed
      // against one class says nothing about another.
      riskConfirmed: false,
      note: state.establishment.note
    }).then(reload).then(function () {
      flash("Risk classification recorded. It is NOT confirmed — record where you read which class this establishment falls in, on the OSH programme screen, and tick the box there.", "ok");
    }).catch(fail);
  });

  syncEntryForm();
  reload().catch(fail);
})();
