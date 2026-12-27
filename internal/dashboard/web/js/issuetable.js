/* kwatch dashboard: the Issues table. One row per issue, the columns
   the reader chose, headers that sort (with a menu and a resizable
   edge: colmenu.js), and rows that update their cells in place so a
   refresh never moves what is being read. A click on a row opens its
   issue beside it (drawer.js). Under 900px wide the rows become
   two-line cards: the title, then "staging · deployment/api · Urgent
   · 6 h" (issues.css). issues.js drives it. */
(function () {
  "use strict";
  var KW = window.KW;
  /* The longest title text kept before a search match, so the match
     shows before the cell cuts the title with "…". */
  var LEAD = 24;

  function href(id) { return "/issues/" + encodeURIComponent(id); }

  function label(key) {
    var c = KW.prefs.column(key);
    return c ? c.label : key;
  }

  /* The "When" column: how long an active issue has been going on,
     when a resolved one resolved. */
  var WHEN = { active: "Going on", resolved: "Resolved", all: "When" };
  function whenSort(status) { return status === "active" ? "duration" : "last"; }

  function objectText(item) {
    return KW.obj(item.workloadKind, item.namespace, item.workload);
  }

  /* breaks lets a long object wrap after "/" and "." ("deployment/
     api.v2"), never inside a word. */
  function breaks(node) {
    var walk = document.createTreeWalker(node, NodeFilter.SHOW_TEXT), list = [];
    while (walk.nextNode()) list.push(walk.currentNode);
    list.forEach(function (t) {
      var parts = t.nodeValue.split(/(?<=[\/.])/);
      if (parts.length < 2) return;
      parts.forEach(function (p, i) {
        t.parentNode.insertBefore(document.createTextNode(p), t);
        if (i < parts.length - 1) t.parentNode.insertBefore(document.createElement("wbr"), t);
      });
      t.parentNode.removeChild(t);
    });
  }

  /* dash is an empty value; cards leave such a line out. */
  function dash(td) {
    td.classList.add("none");
    return KW.el("span", "muted", "–");
  }

  function found(text, terms) {
    var low = (text || "").toLowerCase();
    return terms.some(function (t) { return low.indexOf(t) >= 0; });
  }

  /* titleText: the title, starting a little before the first search
     match when that match would be cut off at the end of the cell. */
  function titleText(title, terms) {
    var low = title.toLowerCase(), at = -1;
    terms.forEach(function (t) {
      var i = low.indexOf(t);
      if (i >= 0 && (at < 0 || i < at)) at = i;
    });
    return at > LEAD * 2 ? "…" + title.slice(at - LEAD) : title;
  }

  /* marks: under the title (never beside it, so they cannot squeeze
     it), only when there is one: "failed again 3 times", Acknowledged, New or
     Changed since the last visit, "Settled on its own", "Stopped
     watching"; "in the cause" when the search matched only the likely cause. */
  function marks(td, item, ctx) {
    var row = KW.el("span", "it-marks");
    row.appendChild(KW.listNotes.sevLabel(item));
    if (item.repeatCount > 0) {
      var rep = row.appendChild(KW.el("span", "i-rep", KW.failedAgain(item.repeatCount).toLowerCase()));
      rep.title = "It recovered and failed again " + KW.plural(item.repeatCount, "time", "times") + ".";
    }
    if (item.leftoverObjects > 0) {
      row.appendChild(KW.chip("c-acked i-left", KW.plural(item.leftoverObjects, "object", "objects"),
        KW.TERMS.paging.leftTitle));
    }
    // Who took it, so nobody needs a column for it: the object that
    // carries the acknowledgement is the tooltip.
    if (item.ackedBy && item.state !== "resolved") {
      row.appendChild(KW.chip("c-acked i-acked", "Acknowledged", "Acknowledged on " + item.ackedBy +
        ": someone is on it."));
    }
    var m = ctx.marks[item.id];
    if (m) row.appendChild(KW.visitChip(m));
    if (KW.isUntold(item)) row.appendChild(KW.untoldMark());
    if (item.stoppedTracking) {
      var stop = row.appendChild(KW.el("span", "i-stopped", "Stopped watching"));
      stop.title = "kwatch stopped watching this issue while it was still failing.";
    }
    if (ctx.terms.length && !found(item.title + " " + item.namespace + " " +
        objectText(item), ctx.terms) && found(item.rootCause, ctx.terms)) {
      var why = row.appendChild(KW.el("span", "i-why", "in the cause"));
      why.title = "The search matched the likely cause: " + item.rootCause;
    }
    if (row.firstChild) td.appendChild(row);
  }

  /* CELLS fill one cell of an issue row. */
  var CELLS = {
    title: function (td, item, ctx) {
      var a = KW.el("a", "it-link");
      // A search shows the whole title, so its match is there to see.
      KW.highlight(a, ctx.terms.length ? titleText(item.title, ctx.terms) :
        KW.shortTitle(item.title, item, true), ctx.terms);
      a.href = href(item.id);
      a.dataset.link = "";
      a.dataset.rowlink = "";
      a.dataset.fk = "row:" + item.id;
      a.title = item.title + (item.why ? "\nWhy: " + item.why : "");
      td.appendChild(a);
      // One muted line of why: the issue page's Why? cut short
      // (item.why), else the part of the title the short one leaves
      // out. Never kwatch's internal cause text.
      // Highlighted as the search matched it.
      if (item.state !== "resolved") {
        KW.rowLine(td, "it-gist", item, function (span) {
          var log = span.querySelector(".row-log");
          span.textContent = "";
          KW.highlight(span, item.line || item.why ||
            KW.causeGist(item.title, item), ctx.terms);
          if (log) span.appendChild(log);
        });
      }
      // Where is hidden at 900-1100px; the namespace stays under the title.
      var ns = td.appendChild(KW.el("span", "it-ns mono", item.namespace || "whole cluster"));
      ns.title = KW.whereText(item);
      marks(td, item, ctx);
      var source = KW.sourceChip ? KW.sourceChip(item) : null;
      if (source) td.appendChild(source);
    },
    /* where: the namespace and the object in one mono cell, the
       namespace first: "shop · deployment/api". */
    where: function (td, item, ctx) {
      var ns = item.namespace || "whole cluster";
      var o = KW.listNotes.namesObject(item) ? "" : objectText(item);
      var first = td.appendChild(KW.el("span", "mono"));
      KW.highlight(first, ns, ctx.terms);
      breaks(first);
      if (o) {
        var second = td.appendChild(KW.el("span", "mono muted c-where-obj"));
        KW.highlight(second, o, ctx.terms);
        breaks(second);
      }
      td.title = KW.whereText(item);
    },
    /* status: a pill only where it tells something: the Active list is
       all "Happening now" and the Resolved list all "Resolved", so those
       say it in words for screen readers alone. */
    status: function (td, item, ctx) {
      var plain = { active: "open", resolved: "resolved" }[ctx.status] === item.state;
      if (!plain) { td.appendChild(KW.stateChip(item.state)); return; }
      var st = KW.STATE[item.state];
      td.appendChild(KW.el("span", "sr-only", st ? st.label : item.state));
      td.classList.add("none");
    },
    started: function (td, item) {
      if (KW.valid(item.firstSeen)) td.appendChild(KW.timeEl(item.firstSeen));
    },
    last: function (td, item) {
      if (item.state === "resolved" && KW.valid(item.resolvedAt)) {
        td.appendChild(KW.timeEl(item.resolvedAt));
        td.classList.add("ok");
        td.dataset.label = "Resolved";
        return;
      }
      if (!KW.valid(item.firstSeen)) return td.appendChild(dash(td));
      td.textContent = KW.forLong(item.firstSeen);
      td.dataset.since = item.firstSeen;
      td.dataset.tick = "last";
      td.dataset.label = "Going on";
      td.title = "Started " + KW.full(item.firstSeen);
    },
    dur: function (td, item) {
      if (!KW.valid(item.firstSeen)) return td.appendChild(dash(td));
      var done = item.state === "resolved" && KW.valid(item.resolvedAt);
      var end = done ? item.resolvedAt : new Date(KW.now()).toISOString();
      if (!done) {
        td.dataset.since = item.firstSeen;
        td.dataset.tick = "dur";
      }
      td.textContent = KW.lasted(item.firstSeen, end);
      td.title = "Started " + KW.full(item.firstSeen);
    },
    ack: function (td, item) {
      if (!item.ackedBy) return td.appendChild(dash(td));
      td.textContent = "Yes";
      td.title = "Acknowledged on " + item.ackedBy;
    }
  };

  function markSig(item, ctx) {
    return (item.rev || "") + "|" + JSON.stringify(ctx.marks[item.id] || "");
  }

  function fillRow(tr, item, ctx) {
    tr.textContent = "";
    var sev = KW.SEVERITY[item.severity];
    tr.className = "it-row " + (ctx.status === "resolved" ? "sev-none" :
      item.state === "resolved" ? "sev-resolved" : sev ? sev.stripe : "sev-low");
    tr.dataset.id = item.id;
    tr.dataset.sev = item.severity || "";
    // rev plus the mark: a mark can change while the issue does not.
    tr.dataset.rev = markSig(item, ctx);
    ctx.cols.forEach(function (key) {
      var td = KW.el("td", "c-" + key);
      td.dataset.label = label(key);
      CELLS[key](td, item, ctx);
      tr.appendChild(td);
    });
  }

  /* newTab: Ctrl, Cmd, Shift or the middle button open the issue page
     in a new tab, like the title link itself. */
  function newTab(e) {
    return e.ctrlKey || e.metaKey || e.shiftKey || e.button === 1;
  }

  /* SORTS: what ascending and descending mean for each sort field, in
     the words the heading's tooltip and menu use. */
  var SORTS = {
    severity: ["Least urgent first", "Most urgent first"],
    title: ["A→Z", "Z→A"], namespace: ["A→Z", "Z→A"], object: ["A→Z", "Z→A"],
    status: ["Happening now first", "Resolved first"],
    started: ["Oldest first", "Newest first"], last: ["Oldest first", "Newest first"],
    duration: ["Shortest first", "Longest first"],
    repeats: ["Fewest repeats first", "Most repeats first"],
    acked: ["Not acknowledged first", "Acknowledged first"]
  };

  /* ---- the table ---- */
  /* issueTable draws into table. hooks: sort(field, dir) orders by a
     column (dir "" flips it), columns() says the columns changed,
     open(id) opens an issue beside the table (drawer.js). */
  KW.issueTable = function (table, hooks) {
    var head = KW.$("thead", table), body = KW.$("tbody", table);
    var ctx = null;

    function sortButton(th, field, text, f) {
      var b = KW.el("button", "it-sort", text);
      b.type = "button";
      b.dataset.sort = field;
      b.dataset.fk = "sort:" + field;
      var words = SORTS[field] || ["Ascending", "Descending"];
      if (f.sort === field) {
        var desc = f.dir ? f.dir === "desc" : DESCENDS[field];
        th.setAttribute("aria-sort", desc ? "descending" : "ascending");
        b.title = "Sorted: " + words[desc ? 1 : 0] + ". Click for " +
          words[desc ? 0 : 1].toLowerCase() + ".";
      } else {
        b.title = "Sort by " + text.toLowerCase();
      }
      b.addEventListener("click", function () { hooks.sort(field, ""); });
      th.appendChild(b);
    }

    function move(key, by) {
      var order = KW.prefs.order(), at = order.indexOf(key);
      var shown = KW.prefs.columns(), next = shown[shown.indexOf(key) + by];
      if (!next || next === "title") return;
      order.splice(at, 1);
      order.splice(order.indexOf(next) + (by > 0 ? 1 : 0), 0, key);
      KW.prefs.setColumns(shown, order);
      hooks.columns(key);
    }

    var headHooks = {
      sort: function (field, dir) { hooks.sort(field, dir); },
      hide: function (key) {
        KW.prefs.setColumns(KW.prefs.columns().filter(function (k) { return k !== key; }));
        hooks.columns();
        KW.announce(KW.prefs.column(key).label + " hidden. Columns above the table shows it again.");
      },
      move: move
    };

    function drawHead(cols, f) {
      var tr = KW.el("tr");
      cols.forEach(function (key) {
        var c = Object.assign({}, KW.prefs.column(key));
        var th = KW.el("th", "c-" + key);
        th.scope = "col";
        if (key === "last") c.sort = whenSort(f.status);
        var text = key === "last" ? WHEN[f.status] : c.short || c.label;
        if (c.sort) sortButton(th, c.sort, text, f);
        else th.appendChild(KW.el("span", "it-th", text));
        th.title = c.short ? c.label : text;
        KW.columnHead.head(th, c, table, cols, headHooks);
        tr.appendChild(th);
      });
      head.textContent = "";
      head.appendChild(tr);
    }

    /* "Going on" and "Duration" of open issues grow with the clock, and
       KW.tickTimes only knows <time> elements, so they tick here; the
       timer ends once the table has left the page. */
    var ticker = window.setInterval(function () {
      if (!table.isConnected) return stop();
      KW.$$("td[data-tick]", table).forEach(function (td) {
        td.textContent = td.dataset.tick === "last" ? KW.forLong(td.dataset.since) :
          KW.lasted(td.dataset.since, new Date(KW.now()).toISOString());
      });
    }, 30000);

    /* stop ends the timer: each visit to the page makes a table, and the
       timer would keep all of it alive. */
    function stop() { window.clearInterval(ticker); }

    /* plainStatus: every row is "Happening now" (Active) or "Resolved"
       (Resolved): a Status column of blanks says nothing, so it is left
       out until a row has another state. */
    function plainStatus(page, f) {
      if (f.status === "resolved") return true;
      return f.status === "active" && (page.incidents || []).every(function (i) {
        return i.state === "open";
      });
    }

    /* draw replaces every row with page (a list response) and returns
       the issue IDs in the order shown. */
    function draw(page, f, o) {
      var plain = plainStatus(page, f);
      var cols = o.cols.filter(function (k) { return !(k === "status" && plain); });
      ctx = { cols: cols, marks: o.marks, terms: o.terms, status: f.status,
        f: f, counts: o.counts ? Object.assign({}, o.counts) : null };
      KW.columnHead.close(false);
      drawHead(cols, f);
      table.classList.toggle("compact", o.density === "compact");
      body.textContent = "";
      var ids = [];
      (page.incidents || []).forEach(function (item) {
        ids.push(item.id);
        var tr = KW.el("tr");
        fillRow(tr, item, ctx);
        body.appendChild(tr);
      });
      KW.listNotes.groupHeads(table, body, ctx, true);
      KW.columnHead.size(table, cols);
      return ids;
    }

    /* patch refreshes, in place, the rows of issues in byId whose
       content changed, and dims rows listed in gone. Nothing moves but
       a row whose level changed: it goes under its level's heading and
       the counts follow. */
    function patch(byId, gone, marks2) {
      if (!ctx) return;
      ctx.marks = marks2;
      var moved = [];
      KW.$$("tr[data-id]", table).forEach(function (tr) {
        var item = byId[tr.dataset.id];
        tr.classList.toggle("is-gone", !!gone[tr.dataset.id]);
        tr.title = gone[tr.dataset.id] ? "No longer in this list. Show the new list to update it." : "";
        if (!item || markSig(item, ctx) === tr.dataset.rev) return;
        var had = tr.contains(document.activeElement), was = tr.dataset.sev;
        fillRow(tr, item, ctx);
        if (had) KW.$("[data-rowlink]", tr).focus({ preventScroll: true });
        tr.classList.add("is-updated");
        if (KW.listNotes.recount(ctx.counts, was, tr.dataset.sev)) {
          moved.push(tr);
        }
      });
      if (moved.length) {
        KW.listNotes.groupHeads(table, body, ctx, false, moved);
      }
    }

    /* A click anywhere on a row, or on its title (Enter on it too),
       opens the issue beside the table; with Ctrl, Cmd, Shift or the
       middle button its page opens in a new tab. Other links and
       buttons in a row do their own thing, and a click that ends a
       text selection opens nothing. */
    table.addEventListener("click", function (e) {
      var tr = e.target.closest("tr[data-id]"), link = e.target.closest("a, button");
      if (!tr || (link && !link.hasAttribute("data-rowlink")) ||
          KW.selecting(tr)) return;
      if (newTab(e)) {
        if (!link) window.open(href(tr.dataset.id), "_blank", "noopener");
        return;
      }
      e.preventDefault();
      hooks.open(tr.dataset.id);
    });
    table.addEventListener("auxclick", function (e) {
      var tr = e.target.closest("tr[data-id]");
      if (e.button !== 1 || !tr || e.target.closest("a, button")) return;
      e.preventDefault();
      window.open(href(tr.dataset.id), "_blank", "noopener");
    });

    return { draw: draw, patch: patch, stop: stop };
  };

  /* DESCENDS: the direction a column starts in (as the API's). */
  var DESCENDS = { severity: true, started: true, last: true, duration: true,
    repeats: true };
  KW.issueTable.DESCENDS = DESCENDS;
  KW.issueTable.SORTS = SORTS;
})();
