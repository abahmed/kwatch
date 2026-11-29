/* kwatch dashboard: "This week", from the insights and trends of
   /api/overview. The Overview says it in one line (KW.weekLine, with a
   link here); the whole part is on the Activity page, under the
   changes (KW.activityWeek).
   Kept quiet on purpose: up to four numbers (none of them a blank),
   all over the issues someone was alerted about, one plain sentence on
   the issues that settled on their own, the week
   chart (trends.js), the top causes beside where the trouble is (five
   rows each, each number saying what it counts) and the rest (kept
   coming back, nodes) as cards of their own below, each shown only when
   it has something to say. Nothing is folded away. Issues that started right after a change are in the
   "Bad releases and changes" block above (status.js). */
(function () {
  "use strict";
  var KW = window.KW;
  var V = KW.viz;
  var SEVS = [["urgent", "page", "s-page"], ["attention", "notify", "s-notify"], ["low", "digest", "s-low"]];
  var TOP = 5;

  function link(href, text, cls) {
    var a = KW.el("a", cls || "ulink", text);
    a.href = href;
    a.dataset.link = "";
    return a;
  }

  function seeAll(c, href, text) {
    c.appendChild(KW.el("p", "pcard-more")).appendChild(link(href, text));
  }

  /* trend: "▲ 9 more than last week" in the failing colour (more
     alerts is worse), "▼ 3 fewer ..." in the success colour, or "same
     as last week": the arrow and the words say it, not the colour
     alone. */
  function trend(diff) {
    var s = KW.el("span", "ov-trend" + (diff > 0 ? " up" : diff < 0 ? " down" : ""));
    if (diff) s.appendChild(KW.el("span", "ov-arrow", diff > 0 ? "▲ " : "▼ ")).setAttribute("aria-hidden", "true");
    s.appendChild(document.createTextNode(!diff ? "same as last week" :
      KW.num(Math.abs(diff)) + (diff > 0 ? " more" : " fewer") + " than last week"));
    return s;
  }

  /* stats: the week in four numbers, each over the issues someone was
     alerted about: those that settled on their own are the side note
     below (settled). An older kwatch without the alerted counts gives
     the plain ones. */
  function totals(ins, tr) {
    var w = KW.weekTotals(ins.days || [], tr);
    var out = { alerted: w.opened - w.untold, resolved: 0, paged: 0 };
    (ins.days || []).forEach(function (d) {
      out.resolved += typeof d.resolvedAlerted === "number" ?
        d.resolvedAlerted : d.resolved || 0;
      out.paged += d.paged || 0;
    });
    return out;
  }

  function stats(ins, tr) {
    var L = KW.TERMS.lists, n = totals(ins, tr);
    var alerted = n.alerted, resolved = n.resolved, paged = n.paged;
    var vs = "", prev = tr && (typeof tr.previousWeekAlerted === "number" ?
      tr.previousWeekAlerted : tr.previousWeek);
    if (typeof prev === "number") {
      var diff = alerted - prev;
      vs = trend(diff);
    }
    var r = tr && (tr.resolveAlerted || tr.resolve);
    var items = [[L.alerted, KW.num(alerted), vs || L.alertedSub],
      [L.resolvedAlerted, KW.num(resolved), L.resolvedAlertedSub],
      [L.alertedOnCall, KW.num(paged), L.alertedOnCallSub, L.noPagerHint],
      // The median names no count of its own: it is over the issues
      // the Resolved card counts (trends.go resolvedIn), so the two
      // cards can never disagree.
      r && r.count ? [L.medianResolveAlerted, KW.duration(r.medianSeconds),
        L.medianResolveAlertedSub] : null].filter(Boolean);
    var dl = KW.el("dl", "ov-stats");
    items.forEach(function (it) {
      var d = dl.appendChild(KW.el("div", "ov-stat"));
      d.appendChild(KW.el("dt", "", it[0]));
      d.appendChild(KW.el("dd", "ov-stat-n", it[1]));
      if (it[2] && it[2].nodeType) d.appendChild(KW.el("dd", "ov-stat-sub")).appendChild(it[2]);
      else if (it[2]) d.appendChild(KW.el("dd", "ov-stat-sub", it[2]));
      // Without a pager, say where urgent issues go.
      if (it[3]) d.appendChild(KW.el("dd", "ov-stat-sub ov-stat-hint", it[3]));
    });
    return dl;
  }

  /* settled: the week's noise in one plain sentence: most issues
     recovered before kwatch had to alert anyone. */
  function settled(ins, tr) {
    var w = KW.weekTotals(ins.days || [], tr);
    if (!w.untold || !w.opened) return null;
    var p = KW.el("p", "ov-settled");
    p.appendChild(KW.el("b", "", KW.num(w.untold)));
    p.appendChild(document.createTextNode(" of " + KW.num(w.opened) +
      " issues settled on their own before anyone was alerted."));
    return p;
  }

  /* watchedDays: "5" or "4½" of the week's days kwatch watched, null
     when it ran the whole week; days is how many the week has. */
  function watchedDays(ins) {
    var w = KW.weekOff(ins.days);
    if (!w.off) return null;
    var whole = Math.floor(w.watched), half = w.watched % 1 ? "½" : "";
    return { n: (whole || !half ? String(whole) : "") + half, w: w };
  }

  /* watching: when kwatch was not running for part of the week, the
     numbers above count only the time it watched; say so, in words. */
  function watching(ins) {
    var d = watchedDays(ins);
    if (!d) return null;
    var p = KW.el("p", "ov-settled ov-watching");
    p.dataset.watched = String(d.w.watched);
    p.textContent = "Based on " + d.n + " of " + d.w.days +
      " days of watching: kwatch was not running for " +
      KW.duration(d.w.off) + " this week, so what happened then is " +
      "not counted.";
    return p;
  }

  /* The colours of these cards mean one thing each, as in Day by day:
     an alert level's colour is that level; "s-open" is issues opened
     this week; "s-done" (the lightest grey) is the rest of a count
     that is not about a level. Each card has its own small key. */
  var OPENED = { cls: "s-open", label: "Opened this week" };

  function causes(list) {
    if (!list || !list.length) return null;
    var c = V.card("Top causes this week", "Kinds of failure, by issues opened this week.", false,
      V.seeAll("/issues?status=all"));
    var max = 0;
    list.forEach(function (x) { max = Math.max(max, x.count); });
    var ul = c.appendChild(KW.el("ul", "viz-rows"));
    list.slice(0, TOP).forEach(function (x) {
      ul.appendChild(V.row({ name: x.label, href: "/issues?status=all&mode=" + encodeURIComponent(x.mode),
        value: KW.plural(x.count, "issue", "issues") + " this week" +
          (x.active ? " · " + KW.num(x.active) + " still going on" : ""), max: max,
        parts: [{ n: x.count, cls: OPENED.cls, label: OPENED.label }] }));
    });
    c.appendChild(V.legend([OPENED]));
    return c;
  }

  /* trouble: the namespaces with active issues, by alert level, with
     how many issues each opened this week (the tile's week; an older
     server sends it only in the trends' top namespaces). */
  function trouble(m, week) {
    var tiles = (m && m.tiles) || [];
    if (!tiles.length) return null;
    var opened = {};
    (week || []).forEach(function (n) { opened[n.namespace] = n.count; });
    tiles.forEach(function (t) { if (typeof t.week === "number") opened[t.namespace] = t.week; });
    var c = V.card("Where the trouble is", "Namespaces with active issues, by alert level.", false,
      V.seeAll("/issues?status=active"));
    var max = 0;
    tiles.forEach(function (t) { max = Math.max(max, t.count); });
    var ul = c.appendChild(KW.el("ul", "viz-rows"));
    tiles.slice(0, TOP).forEach(function (t) {
      var words = [KW.num(t.count) + " active now" + (t.urgent ? " (" + KW.num(t.urgent) + " urgent)" : "")];
      if (typeof opened[t.namespace] === "number") {
        words.push(KW.num(opened[t.namespace]) + " opened this week");
      }
      ul.appendChild(V.row({ name: t.namespace, mono: true, max: max,
        href: "/issues?status=active&namespace=" + encodeURIComponent(t.namespace),
        value: words.join(" · "),
        parts: SEVS.map(function (s) {
          return { n: t[s[0]] || 0, cls: s[2], label: KW.SEVERITY[s[1]].label };
        }) }));
    });
    c.appendChild(V.legend(SEVS.map(function (s) {
      return { cls: s[2], label: KW.SEVERITY[s[1]].label };
    })));
    var more = (m.more || 0) + Math.max(0, tiles.length - TOP);
    if (more) seeAll(c, "/issues?status=active", "+" + KW.plural(more, "more namespace", "more namespaces"));
    return c;
  }

  /* FEW_ON_NODES: below this many issues on the nodes listed, or with
     no node holding two, the card shows no pattern: it is left out. */
  var FEW_ON_NODES = 3;

  function nodes(list) {
    if (!list || !list.length) return null;
    var sum = 0, top = 0;
    list.forEach(function (n) { sum += n.issues || 0; top = Math.max(top, n.issues || 0); });
    if (sum < FEW_ON_NODES || top < 2) return null;
    var c = V.card("Nodes with the most issues", "Nodes the most active issues run on.", false,
      V.seeAll("/issues?status=active"));
    var max = 0;
    list.forEach(function (n) { max = Math.max(max, n.issues); });
    var ul = c.appendChild(KW.el("ul", "viz-rows"));
    list.slice(0, TOP).forEach(function (n) {
      ul.appendChild(V.row({ name: n.name, mono: true, max: max,
        href: "/issues?status=active&node=" + encodeURIComponent(n.name),
        value: KW.plural(n.issues, "issue", "issues") + (n.urgent ? " · " + KW.num(n.urgent) + " urgent" : ""),
        parts: [{ n: n.urgent, cls: "s-page", label: KW.SEVERITY.page.label },
          { n: n.issues - n.urgent, cls: "s-done", label: "Other levels" }] }));
    });
    c.appendChild(V.legend([{ cls: "s-page", label: KW.SEVERITY.page.label },
      { cls: "s-done", label: "Other levels" }]));
    return c;
  }

  function add(grid, cards) {
    cards.forEach(function (c) { if (c) grid.appendChild(c); });
    return grid.childElementCount;
  }

  /* KW.weekLine: the week in one line for the Overview: "This week:
     40 alerted · 0 resolved · 10 sent as urgent · 3 settled on their
     own · Based on 5 of 7 days · The week in detail →" (the link opens
     it on Activity). The settled count shows when some did, the days
     watched when kwatch was not running the whole week. null before
     the week is read. */
  KW.weekLine = function (ins, tr) {
    if (!ins) return null;
    var n = totals(ins, tr), L = KW.TERMS.lists;
    var untold = KW.weekTotals(ins.days || [], tr).untold;
    var d = watchedDays(ins);
    var p = KW.el("p", "ov-weekline");
    p.appendChild(KW.el("b", "", "This week: "));
    p.appendChild(document.createTextNode([
      KW.num(n.alerted) + " alerted", KW.num(n.resolved) + " resolved",
      KW.num(n.paged) + " " + L.alertedOnCall.toLowerCase(),
      untold ? KW.num(untold) + " settled on their own" : "",
      d ? "Based on " + d.n + " of " + d.w.days + " days" : ""
    ].filter(Boolean).join(" · ") + " · "));
    p.appendChild(link("/activity#week", "The week in detail →"));
    return p;
  };

  /* KW.activityWeek: the whole "This week" part (numbers, Day by day,
     patterns) under the Activity page's changes, from /api/overview;
     the Overview keeps only its one line. It reads again as the
     Overview did: on live changes and on its interval, with its ETag
     (a 304 keeps what is drawn). stop() ends it. */
  KW.activityWeek = function (main) {
    var box = main.appendChild(KW.el("section", "ov-week act-week"));
    box.id = "week";
    var part = KW.insightsPart(box), etag = "", zone = "", first = true;
    var pg = KW.poller(function () {
      var q = KW.viz.zone();
      if (q !== zone) etag = "";
      zone = q;
      return KW.api("/api/overview?" + q, { etag: etag }).then(function (r) {
        if (!box.isConnected) return pg.stop();
        if (r.status !== 200 || !r.data) return;
        etag = r.etag;
        part.set(r.data.insights, r.data.trends);
        if (first && location.hash === "#week") box.scrollIntoView();
        first = false;
      });
    }, 20000);
    return { stop: pg.stop };
  };

  /* KW.insightsPart draws the part into box; set() redraws it from an /api/overview answer. */
  KW.insightsPart = function (box) {
    var ins = null, tr = null;
    box.setAttribute("aria-labelledby", "ov-week");
    var h = box.appendChild(KW.el("h2", "ov-h2", "This week (last 7 days)"));
    h.id = "ov-week";
    var nums = box.appendChild(KW.el("div"));
    var week = box.appendChild(KW.el("div", "pgrid"));
    // The patterns of the week: causes, places, repeats and nodes.
    var pat = box.appendChild(KW.el("h2", "ov-h2 ov-pat", "Patterns this week"));
    var main = box.appendChild(KW.el("div", "pgrid"));
    // Kept coming back and the busiest nodes are cards like the
    // others, always shown: the Overview folds nothing away.
    var rest = box.appendChild(KW.el("div", "pgrid ov-rest"));
    // Hidden until the week is read: a failed read leaves no empty heading.
    box.hidden = true;

    function draw() {
      if (!ins) return;
      box.hidden = false;
      nums.textContent = "";
      nums.appendChild(stats(ins, tr));
      var said = settled(ins, tr);
      if (said) nums.appendChild(said);
      var cover = watching(ins);
      if (cover) nums.appendChild(cover);
      week.textContent = "";
      week.appendChild(KW.weekCard(ins.days || [], tr));
      main.textContent = "";
      main.hidden = !add(main, [causes(ins.causes), trouble(ins.namespaces, tr && tr.namespaces)]);
      rest.textContent = "";
      var cards = [tr && tr.noisiest && tr.noisiest.length ? KW.keptComingBack(tr.noisiest) : null,
        nodes(ins.nodes)].filter(Boolean);
      rest.hidden = !add(rest, cards);
      pat.hidden = main.hidden && rest.hidden;
    }

    /* set takes the insights and trends parts of an /api/overview
       answer and redraws. */
    function set(insights, trends) {
      if (!insights && !trends) return;
      if (insights) ins = insights;
      if (trends) tr = trends;
      draw();
    }
    return { set: set };
  };
})();
