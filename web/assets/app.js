/* QuoteBlast — the local interface.
 *
 * Every rule lives in the Go package behind /api: the unit conversions, the tax
 * normalisation, the validity arithmetic, both award shapes. This file reads the
 * answers and draws them. It works nothing out for itself, so there is no second
 * copy of the comparison logic here to drift out of step with the tested one —
 * and in particular it never does arithmetic on money. Amounts arrive as decimal
 * strings and are printed as decimal strings.
 *
 * Everything is built with createElement and textContent rather than innerHTML:
 * a dealer's name, a note or a pasted reply is whatever somebody typed, and it
 * goes into the page as text and never as markup.
 *
 * Every <option> this file creates gets an explicit value. An <option> without
 * one submits its own label text, which is how a placeholder reading "— none —"
 * ends up stored as a value. */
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

  /* option() exists so no <option> in this interface can ever be written
     without a value: the value is the first argument and is always set. */
  function option(value, label) {
    var node = document.createElement("option");
    node.value = value;
    node.textContent = label;
    return node;
  }

  function fill(select, items, selected, placeholder) {
    clear(select);
    if (placeholder) select.appendChild(option("", placeholder));
    items.forEach(function (item) { select.appendChild(option(item.value, item.label)); });
    if (selected !== undefined && selected !== null) select.value = selected;
  }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
    if (message) box.scrollIntoView({ block: "nearest" });
  }

  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (key) {
      var value = params[key];
      if (value === undefined || value === null || value === "") return;
      parts.push(encodeURIComponent(key) + "=" + encodeURIComponent(value));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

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

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function copy(text, what) {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(function () {
        flash(what + " copied. Nothing was sent — paste it where you want it.", "ok");
      }, function () { flash("Could not copy. Select the text and copy it by hand.", "bad"); });
      return;
    }
    flash("Copying is not available here. Select the text and copy it by hand.", "warn");
  }

  /* ---------- the state the page keeps ---------- */

  var state = null;      // the last /api/state payload
  var enquiry = null;    // the last /api/rfq payload for the chosen enquiry
  var lineDraft = [];    // the material list being edited
  var readQuote = null;  // a reply that has been read but not yet recorded

  function symbol(currency) {
    if (currency === "INR") return "₹";
    if (currency === "PHP") return "₱";
    return "";
  }

  function currentCurrency() {
    if (enquiry && enquiry.rfq && enquiry.rfq.currency) return enquiry.rfq.currency;
    if (state && state.settings) return state.settings.currency;
    return "INR";
  }

  /* Money arrives as a decimal string and is printed as one, with the symbol in
     front. The interface never adds, subtracts or rounds money. */
  function amount(decimalString, currency) {
    return symbol(currency || currentCurrency()) + decimalString;
  }

  function currentEnquiryID() {
    var select = byId("enquiry");
    return select && select.value ? select.value : "";
  }

  function asOf() { return byId("asof").value || ""; }

  function unitLabel(code) {
    if (!state) return code;
    for (var i = 0; i < state.units.length; i++) {
      if (state.units[i].code === code) return state.units[i].label;
    }
    return code;
  }

  function unitOptions() {
    return state.units.map(function (unit) { return { value: unit.code, label: unit.label }; });
  }

  function dealerOptions() {
    return state.dealers.map(function (dealer) {
      return { value: dealer.id, label: dealer.name + (dealer.place ? " · " + dealer.place : "") };
    });
  }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));

  function show(name) {
    tabs.forEach(function (button) {
      var on = button.getAttribute("data-tab") === name;
      button.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + button.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
    if (name === "board") drawBoard();
    if (name === "compare") runCompare();
    if (name === "materials") drawMaterials();
    if (name === "send") drawPrepared();
    if (name === "reply") drawReply();
    if (name === "dealers") drawDealers();
    if (name === "settings") drawSettings();
  }

  tabs.forEach(function (button) {
    button.addEventListener("click", function () { show(button.getAttribute("data-tab")); });
  });

  /* ---------- the board ---------- */

  function drawBoard() {
    api("GET", "/api/board" + query({ asOf: asOf() })).then(function (payload) {
      var body = byId("board-table").tBodies[0];
      clear(body);
      byId("board-empty").hidden = payload.rows.length > 0;
      byId("board-table").hidden = payload.rows.length === 0;
      payload.rows.forEach(function (row) {
        var tr = el("tr");
        var chipCell = el("td");
        var chip = el("span", "chip " + row.urgency, urgencyWord(row));
        chipCell.appendChild(chip);
        tr.appendChild(chipCell);

        var title = el("td");
        title.appendChild(el("strong", null, row.title || row.rfqId));
        title.appendChild(el("span", "sub2", row.rfqId + (row.needBy ? " · required by " + row.needBy : "")));
        tr.appendChild(title);

        tr.appendChild(el("td", null, row.site || "—"));
        tr.appendChild(el("td", "num mono", String(row.lines)));

        var dealers = el("td", "mono");
        dealers.appendChild(el("span", null, row.invited + " asked"));
        dealers.appendChild(el("span", "sub2",
          row.prepared + " prepared · " + row.sent + " sent · " + row.replied + " replied" +
          (row.declined ? " · " + row.declined + " declined" : "")));
        tr.appendChild(dealers);

        var quotes = el("td", "mono");
        quotes.appendChild(el("span", null, row.quotes + " in"));
        quotes.appendChild(el("span", "sub2",
          row.live + " live · " + row.expired + " expired · " + row.notStated + " no date" +
          (row.notYetOpen ? " · " + row.notYetOpen + " not open yet" : "")));
        tr.appendChild(quotes);

        tr.appendChild(el("td", null, row.note));

        var acts = el("td", "acts");
        var openIt = el("button", null, "Open");
        openIt.addEventListener("click", function () {
          byId("enquiry").value = row.rfqId;
          loadEnquiry().then(function () { show("compare"); });
        });
        acts.appendChild(openIt);
        tr.appendChild(acts);
        body.appendChild(tr);
      });
    }, fail);
  }

  function urgencyWord(row) {
    switch (row.urgency) {
      case "today": return "runs out today";
      case "soon": return row.daysLeft + " days left";
      case "stale": return "none live";
      case "waiting": return "waiting";
      case "empty": return "not asked";
      default: return row.haveSoonest ? row.daysLeft + " days left" : "live";
    }
  }

  /* ---------- the comparison ---------- */

  function basisParams() {
    var finance = parseFloat(byId("basis-finance").value);
    if (!isFinite(finance) || finance < 0) finance = 0;
    return {
      id: currentEnquiryID(),
      asOf: asOf(),
      tax: byId("basis-tax").value,
      delivery: byId("basis-delivery").value,
      financeBps: Math.round(finance * 100)
    };
  }

  function runCompare() {
    var id = currentEnquiryID();
    if (!id) {
      clear(byId("awards"));
      byId("basis-text").textContent = "";
      byId("matrix-empty").hidden = false;
      byId("matrix-empty").textContent = "Choose an enquiry above, or start one under Material list.";
      return;
    }
    api("GET", "/api/compare" + query(basisParams())).then(drawComparison, fail);
  }

  function drawComparison(comparison) {
    byId("basis-text").textContent = comparison.basisText;

    var warnings = byId("compare-warnings");
    clear(warnings);
    if (comparison.warnings.length) {
      var list = el("ul", "warnlist");
      comparison.warnings.forEach(function (text) { list.appendChild(el("li", null, text)); });
      warnings.appendChild(list);
    }

    drawAwards(comparison);
    drawMatrix(comparison);
    drawExcluded(comparison);

    byId("rounding-note").textContent =
      "Amounts are in " + comparison.basis.currency + ", held as whole " +
      (comparison.basis.currency === "INR" ? "paise" : "centavos") +
      " and never as a decimal fraction. Each line amount, each tax conversion and each freight figure is rounded " +
      "half away from zero once, and a total is the sum of the rounded figures above it — so a column always adds up. " +
      "The basis line above applies to every figure on this page.";
  }

  function drawAwards(comparison) {
    var box = byId("awards");
    var contrastBox = byId("contrast");
    clear(box);
    clear(contrastBox);
    if (!comparison.dealers.length) return;

    var contrast = comparison.contrast;
    if (contrast && contrast.have) {
      var panel = el("div", "contrast");
      panel.appendChild(el("strong", null, contrast.text));
      if (contrast.freightNote) {
        panel.appendChild(document.createTextNode(" "));
        panel.appendChild(document.createTextNode(contrast.freightNote));
      }
      panel.appendChild(el("p", "hint",
        "Both are real orders. Which one is right depends on things this tool cannot see: whether the site can take " +
        "several deliveries, whether a part load changes anybody's freight, who you would rather owe money to."));
      contrastBox.appendChild(panel);
    }

    box.appendChild(awardCard(comparison, comparison.split, contrast && contrast.cheaper === "split"));
    box.appendChild(awardCard(comparison, comparison.single, contrast && contrast.cheaper === "single"));
  }

  function awardCard(comparison, award, cheaper) {
    var card = el("div", "award" + (cheaper ? " cheaper" : ""));
    card.appendChild(el("h3", null, award.title));
    if (!award.possible) {
      card.appendChild(el("p", "impossible", award.why));
      if (!award.picks.length) return card;
    }
    card.appendChild(el("div", "total", amount(award.total, comparison.basis.currency)));
    var money = comparison.basis.currency;
    var line = amount(award.goods, money) + " goods";
    if (comparison.basis.deliveryMode === "delivered") line += " + " + amount(award.delivery, money) + " freight";
    if (award.creditAdj !== "0.00") {
      line += " · credit priced at " + amount(award.creditAdj, money) + " → " + amount(award.ranked, money);
    }
    card.appendChild(el("div", "totalline", line));
    if (award.dealers.length) {
      card.appendChild(el("p", "who2", (award.dealers.length === 1 ? "From " : "Across ") + award.dealers.join(", ")));
    }

    if (award.picks.length) {
      var table = el("table");
      award.picks.forEach(function (pick) {
        var tr = el("tr");
        var what = el("td");
        what.appendChild(document.createTextNode(pick.ref + ". " + pick.item));
        if (award.shape === "split") what.appendChild(el("span", "sub2", pick.dealerName));
        tr.appendChild(what);
        tr.appendChild(el("td", "num", amount(pick.amount, comparison.basis.currency)));
        table.appendChild(tr);
      });
      card.appendChild(table);
    }

    var notes = award.assumptions.concat(award.ties);
    if (award.runnerUp) {
      notes = notes.concat(["Next cheapest is " + award.runnerUp + ", " +
        amount(award.runnerUpGap, comparison.basis.currency) + " more."]);
    }
    if (notes.length) {
      var ul = el("ul");
      notes.forEach(function (text) { ul.appendChild(el("li", null, text)); });
      card.appendChild(ul);
    }
    return card;
  }

  function drawMatrix(comparison) {
    var table = byId("matrix");
    var head = table.tHead, body = table.tBodies[0], foot = table.tFoot;
    clear(head); clear(body); clear(foot);
    byId("matrix-empty").hidden = comparison.dealers.length > 0;
    byId("matrix-empty").textContent = "No quotes recorded on this enquiry yet. Nothing here is a price.";
    table.hidden = comparison.dealers.length === 0;
    if (!comparison.dealers.length) return;

    var headRow = el("tr");
    headRow.appendChild(el("th", null, "Line"));
    headRow.appendChild(el("th", null, "Quantity"));
    comparison.dealers.forEach(function (column) {
      var th = el("th", "dealercol");
      th.appendChild(el("span", null, column.dealerName));
      var chip = el("span", "chip " + column.validity, validityWord(column));
      th.appendChild(document.createElement("br"));
      th.appendChild(chip);
      th.appendChild(el("span", "sub2", column.taxText + " · " + column.deliveryText));
      th.appendChild(el("span", "sub2", column.termsText + " · " + column.source));
      if (!column.comparable) {
        th.appendChild(el("span", "sub2", "NOT IN THIS COMPARISON"));
      }
      headRow.appendChild(th);
    });
    head.appendChild(headRow);

    comparison.lines.forEach(function (row) {
      var tr = el("tr", row.haveBest ? null : "norow");
      var what = el("td");
      what.appendChild(el("strong", null, row.ref + ". " + row.item));
      if (row.spec) what.appendChild(el("span", "sub2", row.spec));
      if (!row.haveBest) what.appendChild(el("span", "sub2", row.noPrice));
      tr.appendChild(what);
      tr.appendChild(el("td", "mono", row.quantity));
      row.cells.forEach(function (cell) { tr.appendChild(cellNode(cell, comparison)); });
      body.appendChild(tr);
    });

    appendFootRow(foot, "Goods", comparison, function (column) { return column.goods; });
    if (comparison.basis.deliveryMode === "delivered") {
      appendFootRow(foot, "Freight", comparison, function (column) { return column.delivery; });
    }
    appendFootRow(foot, "Total on this basis", comparison, function (column) { return column.total; });
    if (comparison.basis.financeBps > 0) {
      appendFootRow(foot, "After pricing their credit", comparison, function (column) { return column.ranked; });
    }

    var coverage = el("tr");
    coverage.appendChild(el("th", null, "Lines priced"));
    coverage.appendChild(el("td", null, ""));
    comparison.dealers.forEach(function (column) {
      var td = el("td", "mono");
      td.appendChild(document.createTextNode(column.linesQuoted + " of " + comparison.lines.length));
      if (column.missingRefs.length) td.appendChild(el("span", "sub2", "missing: " + column.missingRefs.join(", ")));
      if (column.totalCaveat) td.appendChild(el("span", "sub2", column.totalCaveat));
      coverage.appendChild(td);
    });
    foot.appendChild(coverage);
  }

  function appendFootRow(foot, label, comparison, pick) {
    var tr = el("tr");
    tr.appendChild(el("th", null, label));
    tr.appendChild(el("td", null, ""));
    comparison.dealers.forEach(function (column) {
      var td = el("td", "mono");
      if (!column.haveTotal) {
        td.appendChild(el("span", "label", "no total"));
        td.appendChild(el("span", "sub2", "this quote is not on the basis"));
      } else {
        td.appendChild(el("span", "amount", amount(pick(column), comparison.basis.currency)));
      }
      tr.appendChild(td);
    });
    foot.appendChild(tr);
  }

  function validityWord(column) {
    switch (column.validity) {
      case "live": return column.daysLeft === 0 ? "live, last day" : "live, " + column.daysLeft + " days";
      case "expired": return "EXPIRED";
      case "notYet": return "not open yet";
      default: return "no validity given";
    }
  }

  /* A cell is the one place a missing figure could be mistaken for a cheap one.
     Nothing that is not a quoted, reconciled, comparable price prints a number:
     it prints the word for what it is, and the reason underneath. */
  function cellNode(cell, comparison) {
    var td = el("td", "cell " + cell.status + (cell.best ? " best" : ""));
    if (cell.status === "quoted") {
      td.appendChild(el("span", "amount", amount(cell.amount, comparison.basis.currency)));
      if (cell.asQuoted) td.appendChild(el("span", "sub2", "quoted " + cell.asQuoted));
      if (cell.basis) td.appendChild(el("span", "sub2", cell.basis));
      if (cell.assumption) td.appendChild(el("span", "assume", "Assumed: " + cell.assumption));
      if (cell.note) td.appendChild(el("span", "sub2", cell.note));
      return td;
    }
    td.classList.add("gap");
    td.appendChild(el("span", "label", statusWord(cell.status)));
    if (cell.asQuoted) td.appendChild(el("span", "sub2", "they wrote: " + cell.asQuoted));
    if (cell.reason) td.appendChild(el("span", "sub2", cell.reason));
    return td;
  }

  function statusWord(status) {
    switch (status) {
      case "notQuoted": return "not quoted";
      case "declined": return "cannot supply";
      case "unreconcilable": return "cannot be compared";
      case "quoteExcluded": return "quote excluded";
      default: return status;
    }
  }

  function drawExcluded(comparison) {
    var box = byId("excluded");
    clear(box);
    if (!comparison.excluded.length) return;
    var panel = el("div", "excluded");
    panel.appendChild(el("h3", null,
      comparison.excluded.length + " of " + comparison.quotesTotal + " quotes are NOT in the comparison above"));
    comparison.excluded.forEach(function (one) {
      var para = el("div", "one");
      para.appendChild(el("strong", null, one.dealerName + ": "));
      para.appendChild(document.createTextNode(one.reasons.join(" Also, ")));
      panel.appendChild(para);
    });
    panel.appendChild(el("p", "hint",
      "These are not dear quotes. They are quotes that cannot be set against the others on the basis above, which is a " +
      "different thing. Fix what is missing — a validity date, a tax rate, a freight figure — or change the basis, and they come back in."));
    box.appendChild(panel);
  }

  /* ---------- the material list ---------- */

  function drawMaterials() {
    var rfq = enquiry ? enquiry.rfq : null;
    byId("rfq-title").value = rfq ? rfq.title : "";
    byId("rfq-site").value = rfq ? rfq.site : "";
    byId("rfq-notes").value = rfq ? rfq.notes : "";
    byId("rfq-needby").value = rfq ? rfq.needBy : "";
    fill(byId("rfq-currency"), state.currencies.map(function (c) { return { value: c, label: c + " (" + symbol(c) + ")" }; }),
      rfq ? rfq.currency : state.settings.currency);
    lineDraft = rfq ? rfq.lines.map(function (line) {
      return { ref: line.ref, item: line.item, spec: line.spec, qty: line.qty, unit: line.unit,
               packQty: line.pack ? line.pack.qty : "", packUnit: line.pack ? line.pack.unit : "kg" };
    }) : [];
    if (!lineDraft.length) addDraftLine();
    drawLines();
    byId("delete-rfq").disabled = !rfq;
  }

  function addDraftLine() {
    lineDraft.push({ ref: String(lineDraft.length + 1), item: "", spec: "", qty: "", unit: "nos", packQty: "", packUnit: "kg" });
  }

  function drawLines() {
    var body = byId("lines-table").tBodies[0];
    clear(body);
    lineDraft.forEach(function (line, index) {
      var tr = el("tr");
      tr.appendChild(inputCell(line, "ref", "text", "mono"));
      tr.appendChild(inputCell(line, "item", "text"));
      tr.appendChild(inputCell(line, "spec", "text"));
      tr.appendChild(inputCell(line, "qty", "text", "num"));

      var unitCell = el("td");
      var unitSelect = document.createElement("select");
      fill(unitSelect, unitOptions(), line.unit);
      unitSelect.addEventListener("change", function () {
        line.unit = unitSelect.value;
        drawLines();
      });
      unitCell.appendChild(unitSelect);
      tr.appendChild(unitCell);

      var packCell = el("td", "packcell");
      var isPack = false;
      state.units.forEach(function (unit) { if (unit.code === line.unit && unit.pack) isPack = true; });
      if (isPack) {
        var packQty = document.createElement("input");
        packQty.type = "text";
        packQty.className = "num";
        packQty.value = line.packQty;
        packQty.placeholder = "50";
        packQty.addEventListener("input", function () { line.packQty = packQty.value; });
        var packUnit = document.createElement("select");
        fill(packUnit, unitOptions().filter(function (item) {
          var pack = false;
          state.units.forEach(function (unit) { if (unit.code === item.value && unit.pack) pack = true; });
          return !pack;
        }), line.packUnit);
        packUnit.addEventListener("change", function () { line.packUnit = packUnit.value; });
        packCell.appendChild(packQty);
        packCell.appendChild(packUnit);
      } else {
        packCell.appendChild(el("span", "sub2", unitLabel(line.unit) + " is already a measurement"));
      }
      tr.appendChild(packCell);

      var acts = el("td", "acts");
      var remove = el("button", "danger", "Remove");
      remove.addEventListener("click", function () {
        lineDraft.splice(index, 1);
        if (!lineDraft.length) addDraftLine();
        drawLines();
      });
      acts.appendChild(remove);
      tr.appendChild(acts);
      body.appendChild(tr);
    });
  }

  function inputCell(target, field, type, className) {
    var td = el("td");
    var input = document.createElement("input");
    input.type = type;
    if (className) input.className = className;
    input.value = target[field];
    input.addEventListener("input", function () { target[field] = input.value; });
    td.appendChild(input);
    return td;
  }

  function saveRFQ() {
    var payload = {
      id: enquiry ? enquiry.rfq.id : "",
      title: byId("rfq-title").value,
      site: byId("rfq-site").value,
      currency: byId("rfq-currency").value,
      needBy: byId("rfq-needby").value,
      createdOn: enquiry ? enquiry.rfq.createdOn : "",
      notes: byId("rfq-notes").value,
      lines: lineDraft.filter(function (line) { return line.item || line.qty; }).map(function (line) {
        var out = { ref: line.ref, item: line.item, spec: line.spec, qty: line.qty || "0", unit: line.unit };
        if (line.packQty) out.pack = { qty: line.packQty, unit: line.packUnit };
        return out;
      })
    };
    api("PUT", "/api/rfq", payload).then(function (saved) {
      flash("Enquiry " + saved.id + " saved.", "ok");
      return boot(saved.id);
    }).then(function () { drawMaterials(); }, fail);
  }

  /* ---------- prepare and send ---------- */

  function drawPrepared() {
    var box = byId("prepared");
    clear(box);
    var id = currentEnquiryID();
    byId("prepared-empty").hidden = true;
    if (!id) {
      byId("prepared-empty").hidden = false;
      byId("prepared-empty").textContent = "Choose an enquiry first.";
      return;
    }
    var onEnquiry = {};
    (enquiry.invites || []).forEach(function (invite) { onEnquiry[invite.dealerId] = true; });
    fill(byId("add-invite"), dealerOptions().filter(function (item) { return !onEnquiry[item.value]; }),
      "", "— choose a dealer to add —");

    api("GET", "/api/prepared" + query({ id: id })).then(function (payload) {
      clear(box);
      byId("prepared-empty").hidden = payload.messages.length > 0;
      byId("prepared-empty").textContent = "No dealers on this enquiry yet. Add one above.";
      payload.messages.forEach(function (prepared) { box.appendChild(preparedCard(id, prepared)); });
    }, fail);
  }

  function preparedCard(rfqID, prepared) {
    var card = el("div", "prep");
    var head = el("div", "head");
    head.appendChild(el("span", "name", prepared.dealerName));
    head.appendChild(el("span", "chip " + (prepared.state === "replied" ? "ok" : prepared.state), prepared.state));
    if (prepared.sentOn) head.appendChild(el("span", "sub2", "marked sent on " + prepared.sentOn +
      (prepared.channel ? " by " + prepared.channel : "")));
    card.appendChild(head);
    card.appendChild(el("p", "statenote", prepared.stateNote));

    var pre = el("pre", null, prepared.message);
    card.appendChild(pre);

    var row = el("div", "btnrow");
    var copyIt = el("button", "btn", "Copy the message");
    copyIt.className = "btn";
    copyIt.addEventListener("click", function () { copy(prepared.message, "The enquiry"); });
    row.appendChild(copyIt);

    if (prepared.whatsapp) {
      var wa = el("a", "btn ghost", "Open WhatsApp on this device");
      wa.href = prepared.whatsapp;
      wa.target = "_blank";
      wa.rel = "noreferrer noopener";
      row.appendChild(wa);
    }
    if (prepared.sms) {
      var sms = el("a", "btn ghost", "Open a text message");
      sms.href = prepared.sms;
      row.appendChild(sms);
    }
    if (prepared.mail) {
      var mail = el("a", "btn ghost", "Open an email");
      mail.href = prepared.mail;
      row.appendChild(mail);
    }
    card.appendChild(row);

    if (prepared.phoneNote) card.appendChild(el("p", "phonenote", prepared.phoneNote));

    var marks = el("div", "btnrow");
    [["sent", "I have sent this"], ["prepared", "Not sent after all"], ["declined", "They are not quoting"]]
      .forEach(function (pair) {
        if (prepared.state === pair[0]) return;
        var button = el("button", "btn ghost", pair[1]);
        button.addEventListener("click", function () {
          api("PUT", "/api/invite", {
            rfqId: rfqID, dealerId: prepared.dealerId, state: pair[0],
            channel: prepared.channel || "whatsapp", sentOn: "", note: ""
          }).then(function () {
            flash(pair[0] === "sent"
              ? "Marked as sent by you. This tool did not send it and cannot know whether it arrived."
              : "Marked.", "ok");
            return loadEnquiry();
          }).then(drawPrepared, fail);
        });
        marks.appendChild(button);
      });
    var off = el("button", "btn ghost", "Take off this enquiry");
    off.addEventListener("click", function () {
      api("DELETE", "/api/invite" + query({ rfq: rfqID, dealer: prepared.dealerId }))
        .then(loadEnquiry).then(drawPrepared, fail);
    });
    marks.appendChild(off);
    card.appendChild(marks);
    return card;
  }

  /* ---------- recording a reply ---------- */

  var replyModes = Array.prototype.slice.call(document.querySelectorAll("[data-reply]"));
  replyModes.forEach(function (button) {
    button.addEventListener("click", function () {
      var name = button.getAttribute("data-reply");
      replyModes.forEach(function (other) {
        other.setAttribute("aria-pressed", other === button ? "true" : "false");
      });
      byId("reply-paste").hidden = name !== "paste";
      byId("reply-hand").hidden = name !== "hand";
      if (name === "hand") drawHandForm();
    });
  });

  function drawReply() {
    byId("format-hint").textContent = state.formatName +
      " — this tool's own working format, not a standard anybody publishes";
    fill(byId("paste-dealer"), dealerOptions(), "", "— choose the dealer —");
    if (!byId("paste-received").value) byId("paste-received").value = state.today;
    byId("paste-text").placeholder = enquiry ? enquiry.template : "";
    clear(byId("read-result"));
    if (!byId("reply-hand").hidden) drawHandForm();
  }

  function readReply() {
    var id = currentEnquiryID();
    if (!id) { flash("Choose an enquiry first.", "bad"); return; }
    var dealerID = byId("paste-dealer").value;
    if (!dealerID) { flash("Say which dealer this reply came from.", "bad"); return; }
    api("POST", "/api/read-reply", {
      rfqId: id, dealerId: dealerID,
      receivedOn: byId("paste-received").value, text: byId("paste-text").value
    }).then(function (payload) {
      readQuote = payload.quote;
      var box = byId("read-result");
      clear(box);
      var panel = el("div", "readback");
      panel.appendChild(el("h3", null, "This is what was read. Nothing has been recorded yet."));
      if (payload.dealerInReply) {
        panel.appendChild(el("p", "hint", "The reply says it is from “" + payload.dealerInReply +
          "”. You are recording it against " + dealerName(dealerID) + "."));
      }
      if (!payload.hadFormat) {
        panel.appendChild(el("p", "hint", "The text did not start with " + state.formatTag +
          ", so check every figure below against what the dealer actually sent."));
      }
      if (payload.warnings.length) {
        var list = el("ul", "warnlist");
        payload.warnings.forEach(function (text) { list.appendChild(el("li", null, text)); });
        panel.appendChild(list);
      }
      panel.appendChild(el("p", "hint", "Correct anything the dealer meant differently, then record it."));
      box.appendChild(panel);
      quoteForm(box, readQuote, dealerID, "Record this quote");
      flash("Read. Check it, then record it.", "ok");
    }, fail);
  }

  function dealerName(id) {
    var name = id;
    state.dealers.forEach(function (dealer) { if (dealer.id === id) name = dealer.name; });
    return name;
  }

  function drawHandForm() {
    var box = byId("hand-form");
    clear(box);
    if (!currentEnquiryID()) {
      box.appendChild(el("p", "empty", "Choose an enquiry first."));
      return;
    }
    quoteForm(box, blankQuote(), "", "Record this quote");
  }

  function blankQuote() {
    return {
      id: "", dealerId: "", source: "phone", currency: currentCurrency(),
      receivedOn: state.today, recordedAt: "", taxBps: -1, taxIncluded: false,
      deliveryIncluded: false, deliveryStated: false, deliveryCharge: "0.00",
      creditDays: 0, termsNote: "", validFrom: "", validUntil: "", items: [], note: ""
    };
  }

  /* quoteForm is the one place a quote is typed or corrected, used both for a
     reply that has just been read and for a rate taken down over the phone. */
  function quoteForm(box, quote, dealerID, saveLabel) {
    var form = el("div");
    var rows = el("div", "row3");

    var dealerField = field("From", "q-dealer");
    var dealerSelect = document.createElement("select");
    dealerSelect.id = "q-dealer";
    fill(dealerSelect, dealerOptions(), dealerID || quote.dealerId, "— choose the dealer —");
    dealerField.appendChild(dealerSelect);
    rows.appendChild(dealerField);

    var sourceField = field("How it reached you", "q-source");
    var sourceSelect = document.createElement("select");
    sourceSelect.id = "q-source";
    fill(sourceSelect, state.sources.map(function (s) { return { value: s, label: s }; }), quote.source);
    sourceField.appendChild(sourceSelect);
    rows.appendChild(sourceField);

    rows.appendChild(dateField("Received on", "q-received", quote.receivedOn));
    form.appendChild(rows);

    var rows2 = el("div", "row3");
    var taxField = field("Tax footing", "q-tax-footing");
    var taxFooting = document.createElement("select");
    taxFooting.id = "q-tax-footing";
    fill(taxFooting, [
      { value: "exclusive", label: "rates are before tax" },
      { value: "inclusive", label: "rates include tax" },
      { value: "unknown", label: "the quote does not say" }
    ], quote.taxBps < 0 && !quote.taxIncluded ? "unknown" : (quote.taxIncluded ? "inclusive" : "exclusive"));
    taxField.appendChild(taxFooting);
    rows2.appendChild(taxField);

    var rateField = field("Tax rate on the quote", "q-tax-rate", "% — leave blank if they did not say");
    var rateWrap = el("div", "inp");
    var taxRate = document.createElement("input");
    taxRate.type = "number"; taxRate.id = "q-tax-rate"; taxRate.min = "0"; taxRate.max = "100"; taxRate.step = "0.01";
    taxRate.value = quote.taxBps >= 0 ? String(quote.taxBps / 100) : "";
    rateWrap.appendChild(taxRate);
    rateField.appendChild(rateWrap);
    rows2.appendChild(rateField);

    var deliveryField = field("Delivery", "q-delivery");
    var deliverySelect = document.createElement("select");
    deliverySelect.id = "q-delivery";
    fill(deliverySelect, [
      { value: "included", label: "delivered to site, included" },
      { value: "extra", label: "ex-godown, freight stated" },
      { value: "unknown", label: "ex-godown, no freight figure" }
    ], quote.deliveryIncluded ? "included" : (quote.deliveryStated ? "extra" : "unknown"));
    deliveryField.appendChild(deliverySelect);
    rows2.appendChild(deliveryField);
    form.appendChild(rows2);

    var rows3 = el("div", "row3");
    var freightField = field("Freight amount", "q-freight", symbol(quote.currency) + " for the whole load");
    var freightWrap = el("div", "inp");
    var freight = document.createElement("input");
    freight.type = "text"; freight.id = "q-freight"; freight.value = quote.deliveryCharge;
    freightWrap.appendChild(freight);
    freightField.appendChild(freightWrap);
    rows3.appendChild(freightField);

    var creditField = field("Credit", "q-credit", "days");
    var creditWrap = el("div", "inp");
    var credit = document.createElement("input");
    credit.type = "number"; credit.id = "q-credit"; credit.min = "0"; credit.max = "3650"; credit.step = "1";
    credit.value = String(quote.creditDays || 0);
    creditWrap.appendChild(credit);
    creditField.appendChild(creditWrap);
    rows3.appendChild(creditField);

    var termsField = field("Payment note", "q-terms");
    var termsWrap = el("div", "inp");
    var terms = document.createElement("input");
    terms.type = "text"; terms.id = "q-terms"; terms.value = quote.termsNote || "";
    termsWrap.appendChild(terms);
    termsField.appendChild(termsWrap);
    rows3.appendChild(termsField);
    form.appendChild(rows3);

    var rows4 = el("div", "row3");
    rows4.appendChild(dateField("Offer opens", "q-from", quote.validFrom));
    rows4.appendChild(dateField("Holds good until", "q-until", quote.validUntil));
    var noteField = field("Note on the quote", "q-note");
    var noteWrap = el("div", "inp");
    var note = document.createElement("input");
    note.type = "text"; note.id = "q-note"; note.value = quote.note || "";
    noteWrap.appendChild(note);
    noteField.appendChild(noteWrap);
    rows4.appendChild(noteField);
    form.appendChild(rows4);

    form.appendChild(el("p", "hint",
      "A quote with no last day stays out of every comparison: nothing in it says the offer still stands. " +
      "A line you leave blank reads as NOT QUOTED on the comparison — never as nought."));

    var table = el("table", "breakdown lines");
    var head = el("thead");
    var headRow = el("tr");
    ["Line", "Rate", "Per", "Their pack holds", "Cannot supply", "Note"].forEach(function (label) {
      headRow.appendChild(el("th", null, label));
    });
    head.appendChild(headRow);
    table.appendChild(head);
    var body = el("tbody");
    var itemInputs = [];
    (enquiry.rfq.lines || []).forEach(function (line) {
      var existing = null;
      (quote.items || []).forEach(function (item) { if (item.ref === line.ref) existing = item; });
      body.appendChild(itemRow(line, existing, itemInputs, quote.currency));
    });
    table.appendChild(body);
    var wrap = el("div", "tablewrap");
    wrap.appendChild(table);
    form.appendChild(wrap);

    var row = el("div", "btnrow");
    var save = el("button", "btn primary", saveLabel);
    save.addEventListener("click", function () {
      var payload = {
        id: quote.id || "",
        dealerId: dealerSelect.value,
        source: sourceSelect.value,
        currency: quote.currency,
        receivedOn: byId("q-received").value,
        recordedAt: quote.recordedAt || "0001-01-01T00:00:00Z",
        taxBps: taxFooting.value === "unknown" || taxRate.value === "" ? -1 : Math.round(parseFloat(taxRate.value) * 100),
        taxIncluded: taxFooting.value === "inclusive",
        deliveryIncluded: deliverySelect.value === "included",
        deliveryStated: deliverySelect.value === "extra",
        deliveryCharge: deliverySelect.value === "extra" ? (freight.value || "0") : "0",
        creditDays: parseInt(credit.value, 10) || 0,
        termsNote: terms.value,
        validFrom: byId("q-from").value,
        validUntil: byId("q-until").value,
        note: note.value,
        items: []
      };
      if (!payload.dealerId) { flash("Say which dealer this quote came from.", "bad"); return; }
      itemInputs.forEach(function (item) {
        if (item.declined.checked) {
          payload.items.push({ ref: item.ref, price: "0", unit: "", declined: true, note: item.note.value });
          return;
        }
        if (!item.price.value.trim()) return; // silence is NOT nought
        var out = { ref: item.ref, price: item.price.value, unit: item.unit.value, declined: false, note: item.note.value };
        if (item.packQty && item.packQty.value.trim()) out.pack = { qty: item.packQty.value, unit: item.packUnit.value };
        payload.items.push(out);
      });
      if (!payload.items.length) { flash("No rates typed. A quote with nothing priced is not a quote — mark the dealer as not quoting instead.", "bad"); return; }
      api("PUT", "/api/quote", { rfqId: currentEnquiryID(), quote: payload }).then(function (saved) {
        flash("Quote " + saved.id + " recorded from what you entered. Check it against the comparison.", "ok");
        readQuote = null;
        return loadEnquiry();
      }).then(function () { show("compare"); }, fail);
    });
    row.appendChild(save);
    form.appendChild(row);
    box.appendChild(form);
  }

  function itemRow(line, existing, itemInputs, currency) {
    var tr = el("tr");
    var what = el("td");
    what.appendChild(el("strong", null, line.ref + ". " + line.item));
    what.appendChild(el("span", "sub2", line.qty + " " + line.unit + (line.pack ? " of " + line.pack.qty + " " + line.pack.unit : "")));
    tr.appendChild(what);

    var priceCell = el("td");
    var price = document.createElement("input");
    price.type = "text"; price.className = "num";
    price.placeholder = symbol(currency) + " rate";
    price.value = existing && !existing.declined ? existing.price : "";
    priceCell.appendChild(price);
    tr.appendChild(priceCell);

    var unitCell = el("td");
    var unit = document.createElement("select");
    fill(unit, unitOptions(), existing && existing.unit ? existing.unit : line.unit);
    unitCell.appendChild(unit);
    tr.appendChild(unitCell);

    var packCell = el("td", "packcell");
    var packQty = document.createElement("input");
    packQty.type = "text"; packQty.className = "num"; packQty.placeholder = "50";
    packQty.value = existing && existing.pack ? existing.pack.qty : (line.pack ? line.pack.qty : "");
    var packUnit = document.createElement("select");
    fill(packUnit, unitOptions().filter(function (item) {
      var pack = false;
      state.units.forEach(function (u) { if (u.code === item.value && u.pack) pack = true; });
      return !pack;
    }), existing && existing.pack ? existing.pack.unit : (line.pack ? line.pack.unit : "kg"));
    packCell.appendChild(packQty);
    packCell.appendChild(packUnit);
    tr.appendChild(packCell);

    var declinedCell = el("td");
    var declined = document.createElement("input");
    declined.type = "checkbox";
    declined.checked = !!(existing && existing.declined);
    declinedCell.appendChild(declined);
    tr.appendChild(declinedCell);

    var noteCell = el("td");
    var note = document.createElement("input");
    note.type = "text";
    note.value = existing ? (existing.note || "") : "";
    noteCell.appendChild(note);
    tr.appendChild(noteCell);

    itemInputs.push({ ref: line.ref, price: price, unit: unit, packQty: packQty, packUnit: packUnit, declined: declined, note: note });
    return tr;
  }

  function field(label, forID, hint) {
    var wrap = el("div", "field");
    var labelNode = el("label", null, label);
    labelNode.setAttribute("for", forID);
    if (hint) labelNode.appendChild(el("span", "hint", " " + hint));
    wrap.appendChild(labelNode);
    return wrap;
  }

  function dateField(label, id, value) {
    var wrap = field(label, id);
    var inp = el("div", "inp");
    var input = document.createElement("input");
    input.type = "date"; input.id = id; input.value = value || "";
    inp.appendChild(input);
    wrap.appendChild(inp);
    return wrap;
  }

  function drawQuotes() {
    var table = byId("quotes-table");
    var body = table.tBodies[0];
    clear(body);
    var quotes = enquiry ? enquiry.quotes : [];
    byId("quotes-empty").hidden = quotes.length > 0;
    table.hidden = quotes.length === 0;
    quotes.forEach(function (quote) {
      var tr = el("tr");
      var who = el("td");
      who.appendChild(el("strong", null, quote.dealerName || "a dealer no longer on the list"));
      who.appendChild(el("span", "sub2", quote.id + " · " + quote.source));
      tr.appendChild(who);

      var when = el("td", "mono");
      when.appendChild(el("span", null, quote.receivedOn || "—"));
      when.appendChild(el("span", "sub2", "recorded " + (quote.recordedAt || "").slice(0, 10)));
      tr.appendChild(when);

      var basis = el("td");
      basis.appendChild(el("span", null, quote.taxText));
      basis.appendChild(el("span", "sub2", quote.deliveryText));
      basis.appendChild(el("span", "sub2", quote.termsText));
      tr.appendChild(basis);

      var valid = el("td", "mono");
      valid.appendChild(el("span", null, quote.validUntil ? "until " + quote.validUntil : "no date given"));
      if (quote.validFrom) valid.appendChild(el("span", "sub2", "from " + quote.validFrom));
      tr.appendChild(valid);

      tr.appendChild(el("td", "num mono", String(quote.items.length)));

      var acts = el("td", "acts");
      var edit = el("button", null, "Correct");
      edit.addEventListener("click", function () {
        var box = byId("read-result");
        clear(box);
        var panel = el("div", "readback");
        panel.appendChild(el("h3", null, "Correcting " + quote.id + " from " + (quote.dealerName || "")));
        panel.appendChild(el("p", "hint", "Saving replaces what is recorded against this dealer on this enquiry."));
        box.appendChild(panel);
        quoteForm(box, quote, quote.dealerId, "Save the correction");
        box.scrollIntoView({ block: "nearest" });
      });
      acts.appendChild(edit);
      var remove = el("button", "danger", "Delete");
      remove.addEventListener("click", function () {
        api("DELETE", "/api/quote" + query({ rfq: enquiry.rfq.id, id: quote.id }))
          .then(function () {
            flash("Quote " + quote.id + " deleted.", "ok");
            return loadEnquiry();
          }).then(drawReply, fail);
      });
      acts.appendChild(remove);
      tr.appendChild(acts);
      body.appendChild(tr);
    });
  }

  /* ---------- dealers ---------- */

  function drawDealers() {
    var body = byId("dealers-table").tBodies[0];
    clear(body);
    state.dealers.forEach(function (dealer) {
      var tr = el("tr");
      tr.appendChild(el("td", null, dealer.name));
      tr.appendChild(el("td", "mono", dealer.phone || "—"));
      tr.appendChild(el("td", null, dealer.email || "—"));
      tr.appendChild(el("td", null, dealer.place || "—"));
      tr.appendChild(el("td", null, dealer.deals || "—"));
      var acts = el("td", "acts");
      var edit = el("button", null, "Edit");
      edit.addEventListener("click", function () {
        byId("dealer-name").value = dealer.name;
        byId("dealer-phone").value = dealer.phone;
        byId("dealer-email").value = dealer.email;
        byId("dealer-place").value = dealer.place;
        byId("dealer-deals").value = dealer.deals;
        byId("dealer-notes").value = dealer.notes;
        byId("save-dealer").setAttribute("data-id", dealer.id);
        flash("Editing " + dealer.name + ". Save to replace their record.", "ok");
      });
      acts.appendChild(edit);
      var remove = el("button", "danger", "Remove");
      remove.addEventListener("click", function () {
        api("DELETE", "/api/dealer" + query({ id: dealer.id })).then(function () {
          flash(dealer.name + " removed.", "ok");
          return boot(currentEnquiryID());
        }).then(drawDealers, fail);
      });
      acts.appendChild(remove);
      tr.appendChild(acts);
      body.appendChild(tr);
    });
  }

  function saveDealer() {
    var button = byId("save-dealer");
    api("PUT", "/api/dealer", {
      id: button.getAttribute("data-id") || "",
      name: byId("dealer-name").value,
      phone: byId("dealer-phone").value,
      email: byId("dealer-email").value,
      place: byId("dealer-place").value,
      deals: byId("dealer-deals").value,
      notes: byId("dealer-notes").value
    }).then(function (saved) {
      flash(saved.name + " saved to your local data file.", "ok");
      clearDealerForm();
      return boot(currentEnquiryID());
    }).then(drawDealers, fail);
  }

  function clearDealerForm() {
    ["dealer-name", "dealer-phone", "dealer-email", "dealer-place", "dealer-deals", "dealer-notes"]
      .forEach(function (id) { byId(id).value = ""; });
    byId("save-dealer").removeAttribute("data-id");
  }

  /* ---------- settings ---------- */

  function drawSettings() {
    byId("set-business").value = state.settings.business;
    fill(byId("set-currency"), state.currencies.map(function (c) { return { value: c, label: c + " (" + symbol(c) + ")" }; }),
      state.settings.currency);
    byId("set-dial").value = state.settings.dialCode;
    byId("set-tax").value = state.settings.taxMode;
    byId("set-delivery").value = state.settings.deliveryMode;
    byId("set-ref-days").value = String(state.settings.creditRefDays);
  }

  function saveSettings() {
    api("PUT", "/api/settings", {
      business: byId("set-business").value,
      currency: byId("set-currency").value,
      dialCode: byId("set-dial").value,
      taxMode: byId("set-tax").value,
      deliveryMode: byId("set-delivery").value,
      financeBps: state.settings.financeBps,
      creditRefDays: parseInt(byId("set-ref-days").value, 10) || 0
    }).then(function (payload) {
      state = payload;
      flash("Settings saved.", "ok");
      drawSettings();
    }, fail);
  }

  /* ---------- loading ---------- */

  function loadEnquiry() {
    var id = currentEnquiryID();
    if (!id) { enquiry = null; return Promise.resolve(); }
    return api("GET", "/api/rfq" + query({ id: id })).then(function (payload) {
      enquiry = payload;
      drawQuotes();
    });
  }

  function boot(preferred) {
    return api("GET", "/api/state").then(function (payload) {
      state = payload;
      byId("data-file").textContent = payload.dataFile;
      byId("data-file").title = "Your enquiries, dealers and quotes live in this one file: " + payload.dataFile;
      if (!byId("asof").value) byId("asof").value = payload.today;
      byId("basis-tax").value = payload.settings.taxMode;
      byId("basis-delivery").value = payload.settings.deliveryMode;
      if (!byId("basis-finance").value) byId("basis-finance").value = String(payload.settings.financeBps / 100);
      return api("GET", "/api/board" + query({ asOf: asOf() }));
    }).then(function (board) {
      var chosen = preferred || currentEnquiryID();
      fill(byId("enquiry"), board.rows.map(function (row) {
        return { value: row.rfqId, label: (row.title || row.rfqId) + " · " + row.rfqId };
      }), "", board.rows.length ? "— choose an enquiry —" : "— no enquiries yet —");
      if (chosen) byId("enquiry").value = chosen;
      if (!byId("enquiry").value && board.rows.length) byId("enquiry").value = board.rows[0].rfqId;
      return loadEnquiry();
    });
  }

  /* ---------- wiring ---------- */

  byId("enquiry").addEventListener("change", function () {
    loadEnquiry().then(function () {
      var open = document.querySelector("[data-tab][aria-pressed='true']");
      show(open ? open.getAttribute("data-tab") : "board");
    }, fail);
  });
  byId("asof").addEventListener("change", function () {
    var open = document.querySelector("[data-tab][aria-pressed='true']");
    show(open ? open.getAttribute("data-tab") : "board");
  });
  ["basis-tax", "basis-delivery", "basis-finance"].forEach(function (id) {
    byId(id).addEventListener("change", runCompare);
  });
  byId("new-enquiry").addEventListener("click", function () {
    enquiry = null;
    byId("enquiry").value = "";
    lineDraft = [];
    show("materials");
  });
  byId("add-line").addEventListener("click", function () { addDraftLine(); drawLines(); });
  byId("save-rfq").addEventListener("click", saveRFQ);
  byId("delete-rfq").addEventListener("click", function () {
    if (!enquiry) return;
    api("DELETE", "/api/rfq" + query({ id: enquiry.rfq.id })).then(function () {
      flash("Enquiry deleted, with every quote recorded on it.", "ok");
      enquiry = null;
      byId("enquiry").value = "";
      return boot("");
    }).then(function () { show("board"); }, fail);
  });
  byId("add-invite").addEventListener("change", function () {
    var dealerID = byId("add-invite").value;
    if (!dealerID || !currentEnquiryID()) return;
    api("PUT", "/api/invite", {
      rfqId: currentEnquiryID(), dealerId: dealerID, state: "prepared", channel: "whatsapp", sentOn: "", note: ""
    }).then(function () {
      flash("Added. The message is PREPARED, not sent.", "ok");
      return loadEnquiry();
    }).then(drawPrepared, fail);
  });
  byId("read-reply").addEventListener("click", readReply);
  byId("copy-template").addEventListener("click", function () {
    if (!enquiry) { flash("Choose an enquiry first.", "bad"); return; }
    copy(enquiry.template, "The blank reply block");
  });
  byId("save-dealer").addEventListener("click", saveDealer);
  byId("clear-dealer").addEventListener("click", clearDealerForm);
  byId("save-settings").addEventListener("click", saveSettings);

  boot("").then(function () { show("board"); }, fail);
})();
