/* kwatch dashboard: the short notes of the Issues page: the line under
   the title ("23 issues happening now · 0 match"), what a refused search
   says (a 400 with its reason and the word it choked on) and the note
   that the rows shown are of the last list. issues.js uses them. */
(function () {
  "use strict";
  var KW = window.KW;
  var LQ = function () { return KW.listQuery; };

  /* subtitle: how many issues there are. While filters hide some, it
     still says how many are happening now, then how many match. */
  function subtitle(f, data) {
    var rest = f.status === "resolved" ? " · kwatch keeps resolved issues for 7 days" : "";
    if (LQ().used(f)) {
      if (f.status === "active" && KW.activeTotal !== undefined) {
        return KW.plural(KW.activeTotal, "issue", "issues") + " happening now · " +
          KW.num(data.total) + " match";
      }
      return KW.plural(data.total, "issue", "issues") + " match" + rest;
    }
    return KW.plural(data.total, "issue", "issues") +
      (f.status === "active" ? " happening now" : f.status === "resolved" ?
        " resolved · kwatch keeps them for 7 days" : " in the last 7 days");
  }

  /* badRequest: the server's plain sentence (res.data.error) with the
     word it choked on (term) marked, and "Clear filters". */
  function badRequest(res, onClear) {
    var d = res.data || {}, term = String(d.term || "");
    var box = KW.el("div", "badreq");
    box.setAttribute("role", "alert");
    var p = box.appendChild(KW.el("p"));
    // A term that is only the name of a setting ("q") is not a word.
    var low = [term.toLowerCase()].filter(function (t) { return t && t !== d.param; });
    KW.highlight(p, d.error || "kwatch can't use this search.", low);
    if (low.length && !p.querySelector("mark")) {
      p.appendChild(document.createTextNode(" From: "));
      p.appendChild(KW.el("mark", "hl", term));
    }
    var b = box.appendChild(KW.el("button", "btn btn-sm", "Clear filters"));
    b.type = "button";
    b.addEventListener("click", onClear);
    return box;
  }

  /* stale: the reader changed the view but the list could not be read,
     so the rows are of the view before. */
  function stale() {
    var n = KW.el("p", "notice n-degraded",
      "Showing the last list. This filter applies when kwatch is reachable.");
    n.setAttribute("role", "status");
    return n;
  }

  /* ---- the rows' parts (issuetable.js) ---- */

  /* sevLabel: the one severity signal of a row besides its colour
     bar: the level in words ("Urgent"), greyed with the settled
     tooltip when it settled before alerting (KW.settledChip's rule),
     and "· not told yet" while kwatch is still confirming it. */
  function sevLabel(item) {
    var s = KW.SEVERITY[item.severity], settled = KW.isUntold(item);
    var el = KW.el("span", "i-sev " + (settled ? "i-sev-settled" :
      "i-sev-" + item.severity), s ? s.label : item.severity);
    el.title = settled ? KW.TERMS.settled.wasTitle : s ? s.title : "";
    if (item.untold && item.state === "settling") {
      el.appendChild(KW.el("span", "i-sev-wait", " · not told yet"));
      el.title = [el.title, "kwatch is confirming it: nobody was " +
        "told yet."].filter(Boolean).join(" ");
    }
    return el;
  }

  /* namesObject: the title already names the row's object, so Where
     says only the namespace ("Deployment api" needs no "deployment/
     api" beside it; "Leftovers of …" does). The name counts as a
     whole name, as the title names an object: after its kind
     ("Deployment api"), first ("api in shop") or before its
     namespace ("… api in shop"). "rapid", "API server", "webhook" and
     the namespace phrase "in service-b" do not name "api", "service-a" or
     "service-b". */
  function namesObject(item) {
    var name = String(item.workload || ""), t = String(item.title || "");
    var kind = String(item.workloadKind || item.kind || "")
      .split("/").pop().toLowerCase();
    var ns = String(item.namespace || "");
    for (var at = t.indexOf(name); name && at >= 0;
      at = t.indexOf(name, at + 1)) {
      var end = at + name.length, before = t.slice(0, at);
      if (/[.]/.test(t.charAt(at - 1)) || NAMECH.test(t.charAt(at - 1)) ||
        NAMECH.test(t.charAt(end)) ||
        (t.charAt(end) === "." && NAMECH.test(t.charAt(end + 1)))) {
        continue;
      }
      if (/(^|\s)in $/.test(before) && (!ns || ns === name)) continue;
      if (at === 0 || (kind && before.toLowerCase()
        .slice(-kind.length - 1) === kind + " ") ||
        (ns && t.slice(end, end + ns.length + 4) === " in " + ns)) {
        return true;
      }
    }
    return false;
  }
  /* NAMECH: what a Kubernetes name is made of besides "." (a dot
     ends a sentence when no name follows it). */
  var NAMECH = /[A-Za-z0-9_\-\/]/;

  /* GROUPS: the headings of the default order ("Most urgent, then
     newest"), most urgent first: plain headings over the rows of each
     level. Quiet rows show when the reader filters for them. A level
     kwatch does not know (a newer server's) goes under "Other", never
     silently under another level. */
  var GROUPS = { page: "Urgent", notify: "Needs attention",
    digest: "Low", silent: "Quiet", other: "Other" };
  var ORDER = ["page", "notify", "digest", "silent", "other"];
  function groupOf(tr) {
    var sev = tr.dataset.sev;
    return sev !== "other" && GROUPS[sev] ? sev : "other";
  }

  /* place moves each row of moved (its level changed) in rows to just
     after the last row whose level is as urgent or more, which is the
     end of its level's rows in the server's order. Other rows stay. */
  function place(rows, moved) {
    (moved || []).forEach(function (tr) {
      rows.splice(rows.indexOf(tr), 1);
      var rank = ORDER.indexOf(groupOf(tr)), at = 0;
      rows.forEach(function (r, i) {
        if (ORDER.indexOf(groupOf(r)) <= rank) at = i + 1;
      });
      rows.splice(at, 0, tr);
    });
    return rows;
  }

  /* groupHeads groups the rows of table in the default order of the
     Active list only (the server orders it by level; Resolved and All
     open newest first): one <tbody> per level, its first row the
     heading "Urgent (3)" (th scope=rowgroup). Rows keep the server's
     order; each reads its level from data-sev, and the rows in moved
     (the table's patch: their level changed) go under their heading.
     ctx.counts are the list's by level (the facets), null when a
     search kept only some rows: the rows on the page are counted then.
     body is the table's own <tbody>: it holds the rows when not
     grouped, and all of a fresh draw (fresh: older groups go). */
  function groupHeads(table, body, ctx, fresh, moved) {
    var grouped = !ctx.f.sort && ctx.f.status === "active", tb = body;
    var rows = KW.$$("tr[data-id]", fresh ? body : table);
    var counts = ctx.counts, had = document.activeElement, own = {};
    // The rows' own level word hides under a heading (issues.css).
    table.classList.toggle("it-grouped", grouped);
    if (grouped) place(rows, moved);
    KW.$$("tbody.it-gbody", table).forEach(function (b) {
      table.removeChild(b);
    });
    rows.forEach(function (tr) {
      own[groupOf(tr)] = (own[groupOf(tr)] || 0) + 1;
    });
    rows.forEach(function (tr, i) {
      var g = groupOf(tr);
      if (grouped && (!i || groupOf(rows[i - 1]) !== g)) {
        var n = counts && counts[g] >= own[g] ? counts[g] : own[g];
        tb = table.appendChild(KW.el("tbody", "it-gbody"));
        var head = tb.appendChild(KW.el("tr", "it-group"));
        tb.dataset.group = head.dataset.group = g;
        var th = head.appendChild(KW.el("th", "",
          GROUPS[g] + " (" + KW.num(n) + ")"));
        th.scope = "rowgroup";
        th.colSpan = ctx.cols.length;
      }
      tb.appendChild(tr);
    });
    // Moving a row takes the focus from what is in it: put it back.
    if (had && had !== document.activeElement && table.contains(had)) {
      had.focus({ preventScroll: true });
    }
  }

  /* recount moves one issue from level was to level now in counts
     (when known) and reports whether its level changed. */
  function recount(counts, was, now) {
    if (was === now) return false;
    if (counts && counts[was] > 0) counts[was] -= 1;
    if (counts && typeof counts[now] === "number") counts[now] += 1;
    return true;
  }

  KW.listNotes = { subtitle: subtitle, badRequest: badRequest,
    stale: stale, sevLabel: sevLabel, namesObject: namesObject,
    groupHeads: groupHeads, recount: recount };
})();
