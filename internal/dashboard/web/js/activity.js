/* kwatch dashboard: the Activity page (/activity), what changed
   recently: from /api/activity, the issues that are new, got more
   urgent, came back or were resolved in the last 24 hours (or the last
   hour, ?since=1h, or 7 days, ?since=7d; the last choice is kept in
   this browser), newest first, at most what the server sends, each a
   link to its issue page. One line counts them by kind. Changes nobody
   was told about (an issue that settled on its own, and its
   resolve) are left out unless the reader shows them (?untold=1); a
   link says how many there are. It reads the feed with its ETag, so
   an unchanged feed costs a 304. */
(function () {
  "use strict";
  var KW = window.KW;
  var T = KW.TERMS.activity;
  var ORDER = ["new", "urgent", "reopened", "resolved"];
  var WINDOWS = { "1h": "the last hour", "24h": "the last 24 hours", "7d": "the last 7 days" };
  var BUTTONS = { "1h": "Last hour", "24h": "Last 24 hours", "7d": "Last 7 days" };
  /* DEFAULT is the window shown without ?since= and without a choice
     kept in this browser (view option actSince). */
  var DEFAULT = "24h";
  /* TALLY: each kind counted in words, "25 issues started". */
  var TALLY = {
    "new": function (n) { return KW.num(n) + (n === 1 ? " issue" : " issues") + " started"; },
    urgent: function (n) { return KW.num(n) + " got more urgent"; },
    reopened: function (n) { return KW.num(n) + " came back"; },
    resolved: function (n) { return KW.num(n) + " resolved"; }
  };
  /* A burst: this many rows or more at one minute, of one kind, show
     the first SHOWN and fold the rest. */
  var BURST = 4, SHOWN = 2;

  function lower(s) { return s.charAt(0).toLowerCase() + s.slice(1); }

  /* who: "api in shop", "datadog-webhook in the whole cluster". */
  function who(e) {
    var name = e.workload || KW.shortTitle(e.title, e);
    return name + " in " + (e.namespace || "the whole cluster");
  }

  /* verb: what happened, the end of the sentence. */
  function verb(e) {
    if (e.kind === "resolved") {
      if (e.untold) return T.settled;
      var from = KW.now(), took = e.lasted > 0 ? KW.lasted(new Date(from).toISOString(),
        new Date(from + e.lasted * 1000).toISOString()) : "";
      return T.resolved + (took ? " after " + took : "");
    }
    if (e.kind === "urgent") {
      return T.urgent + " (" + lower(KW.TERMS.severity.page.level) + ")";
    }
    var say = T[e.kind] || e.kind;
    return e.untold ? say + "; " + lower(KW.TERMS.notAlerted) : say;
  }

  var DAYS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
  var MONS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep",
    "Oct", "Nov", "Dec"];

  /* parts: year, month, day and weekday of a time in the zone the page
     shows (local or UTC, KW.utc). */
  function parts(ms) {
    var d = new Date(ms);
    return KW.utc ? [d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate(), d.getUTCDay()] :
      [d.getFullYear(), d.getMonth(), d.getDate(), d.getDay()];
  }

  /* dayKey: one value per calendar day, for telling days apart. */
  function dayKey(ms) { return parts(ms).slice(0, 3).join("-"); }

  /* dayBefore: the dayKey of the calendar day before the day of ms in
     the zone shown, counted in days, not 24 hours: a day that a clock
     change made 23 or 25 hours long is still one day. */
  function dayBefore(ms) {
    var p = parts(ms);
    return dayKey(KW.utc ? Date.UTC(p[0], p[1], p[2] - 1, 12) :
      new Date(p[0], p[1], p[2] - 1, 12).getTime());
  }

  /* dayLabel: "Today", "Yesterday", else "Mon 23 Nov", with the year
     only when it is not this year. */
  function dayLabel(iso) {
    var ms = Date.parse(iso), p = parts(ms), now = KW.now();
    if (dayKey(ms) === dayKey(now)) return "Today";
    if (dayKey(ms) === dayBefore(now)) return "Yesterday";
    var out = DAYS[p[3]] + " " + p[2] + " " + MONS[p[1]];
    return p[0] === parts(now)[0] ? out : out + " " + p[0];
  }

  /* clock: just the time of day ("14:02"; "14:02 UTC" in UTC), the
     exact date and time with seconds in the tooltip. */
  function clock(iso) {
    var d = new Date(iso);
    var t = KW.el("time", "", KW.hhmm(d) + (KW.utc ? " UTC" : ""));
    t.setAttribute("datetime", iso);
    t.title = KW.full(iso);
    return t;
  }

  /* ago: how long ago, under the time of a row of today only ("3 h
     ago"; it ticks, KW.tickTimes); an older day's heading says when. */
  function ago(at, iso) {
    if (dayKey(Date.parse(iso)) !== dayKey(KW.now())) return;
    var t = at.appendChild(KW.el("span", "act-ago"))
      .appendChild(KW.el("time", "", KW.rel(iso)));
    t.setAttribute("datetime", iso);
    t.dataset.rel = iso;
    t.dataset.prefix = "";
  }

  /* row: when (the clock time; its day is the heading above), one sentence saying
     what happened to which workload, and how urgent it is. The
     issue's own title is the row's tooltip: under the sentence it
     mostly said the same again. */
  function row(e) {
    var li = KW.el("li");
    var a = li.appendChild(KW.el("a", "act-row"));
    a.href = "/issues/" + encodeURIComponent(e.id);
    a.dataset.link = "";
    a.dataset.rowlink = "";
    var at = a.appendChild(KW.el("span", "act-at"));
    at.appendChild(clock(e.at));
    ago(at, e.at);
    var body = a.appendChild(KW.el("span", "act-body"));
    var line = body.appendChild(KW.el("span", "act-line"));
    line.appendChild(KW.el("b", "act-who", who(e)));
    line.appendChild(KW.el("span", "act-verb", ": " + verb(e)));
    if (e.title) {
      a.title = e.title;
      body.appendChild(KW.el("span", "act-title", KW.shortTitle(e.title, e)));
    }
    var chips = a.appendChild(KW.el("span", "act-chips"));
    // "Was Urgent" only for a resolved issue people were alerted about;
    // one that settled on its own shows its level greyed (the verb
    // already says it settled).
    chips.appendChild(e.kind === "resolved" && e.untold ? KW.settledChip(e.severity) :
      KW.severityChip(e.severity, e.kind === "resolved" ? "Was " : ""));
    return li;
  }

  /* fold: the rest of a burst behind one line, "6 more resolved at
     14:55". open says which folds the reader has open. */
  function fold(rows, e, open) {
    var li = KW.el("li", "act-burst");
    var at = KW.hhmm(new Date(e.at)) + (KW.utc ? " UTC" : "");
    var key = KW.hm(e.at).textContent + " " + e.kind;
    var ul = KW.el("ul", "act-sub");
    rows.forEach(function (x) { ul.appendChild(row(x)); });
    var names = rows.map(function (x) {
      return x.workload || KW.shortTitle(x.title, x);
    });
    var named = names.slice(0, 3).join(", ") +
      (names.length > 3 ? " and " + KW.num(names.length - 3) + " more" : "");
    var d = li.appendChild(KW.reveal("act-fold", KW.num(rows.length) +
      " more " + T[e.kind] + " at " + at + ": " + named, [ul], { open: !!open[key],
      onToggle: function (on) { open[key] = on; } }));
    d.dataset.burst = key;
    return li;
  }

  /* drawRows puts events in list, folding bursts, with a heading at
     each new day and a marker where kwatch was not running (spans),
     so a jump in time is not read as a quiet one. whole says the list
     reaches the window's start, so a gap older than the last event
     belongs at the end. */
  function drawRows(list, events, open, spans, whole) {
    var i = 0, prev = null, seen = {}, day = "";
    function gaps(after) {
      KW.offBetween(spans, after, prev, seen).forEach(function (sp) {
        list.appendChild(KW.offMarker("li", sp, "act-off"));
      });
    }
    while (i < events.length) {
      var e = events[i], key = KW.hm(e.at).textContent + e.kind, j = i;
      gaps(Date.parse(e.at));
      if (day !== dayKey(Date.parse(e.at))) {
        day = dayKey(Date.parse(e.at));
        var h = list.appendChild(KW.el("li", "act-day"));
        h.appendChild(KW.el("h3", "", dayLabel(e.at)));
      }
      prev = Date.parse(e.at);
      while (j < events.length && events[j].kind === e.kind &&
        KW.hm(events[j].at).textContent + events[j].kind === key) j++;
      var n = j - i, shown = n >= BURST ? SHOWN : n;
      for (var k = i; k < i + shown; k++) list.appendChild(row(events[k]));
      if (n > shown) list.appendChild(fold(events.slice(i + shown, j), e, open));
      i = j;
    }
    if (whole) gaps(null);
  }

  /* tally: "25 issues started, 4 got more urgent and 21 resolved", from
     the server's counts for the whole window (kinds), else from the
     events shown. */
  function tally(events, kinds) {
    var n = kinds || {};
    if (!kinds) events.forEach(function (e) { n[e.kind] = (n[e.kind] || 0) + 1; });
    var parts = ORDER.filter(function (k) { return n[k]; }).map(function (k) {
      return TALLY[k](n[k]);
    });
    if (parts.length < 2) return parts.join("");
    return parts.slice(0, -1).join(", ") + " and " + parts[parts.length - 1];
  }

  // STEP events at first; "Show more" adds twice as many, up to MAX
  // (the API's limit).
  var STEP = 20, MAX = 200;

  KW.activityView = function (main) {
    var query = new URLSearchParams(location.search);
    var since = WINDOWS[query.get("since")] ? query.get("since") :
      WINDOWS[KW.store.get("actSince")] ? KW.store.get("actSince") : DEFAULT;
    var untold = query.get("untold") === "1";
    var etag = "", seq = 0, limit = STEP, open = {};
    var pg = KW.pageView(main, { title: "Activity", tab: "Activity · kwatch", read: load,
      sub: "What changed recently: issues that started, got more urgent, came back or were resolved. Newest first." });
    var sw = pg.body.appendChild(KW.el("div", "tz act-sw"));
    sw.setAttribute("role", "group");
    sw.setAttribute("aria-label", "Show changes from");
    var buttons = ["1h", "24h", "7d"].map(function (w) {
      var b = sw.appendChild(KW.el("button", "tz-b", BUTTONS[w]));
      b.type = "button";
      b.dataset.actSince = w;
      return b;
    });
    var line = pg.body.appendChild(KW.el("p", "act-sum"));
    var list = pg.body.appendChild(KW.el("ul", "act-list"));
    var more = pg.body.appendChild(KW.el("p", "act-more"));
    var moreText = more.appendChild(KW.el("span"));
    var moreB = more.appendChild(KW.el("button", "btn btn-sm act-moreb", "Show more"));
    moreB.type = "button";
    var quiet = pg.body.appendChild(KW.el("p", "act-quiet"));
    var quietB = quiet.appendChild(KW.el("button", "link"));
    quietB.type = "button";
    quietB.dataset.actUntold = "";
    // The week: its numbers, Day by day and its patterns.
    var weekBox = pg.body.appendChild(KW.el("section", "ov-week ov-weekbox"));
    weekBox.id = "week";
    var week = KW.insightsPart(weekBox);
    var weekTag = "", shown = location.hash !== "#week";
    pg.body.hidden = true;

    function readWeek() {
      return KW.api("/api/overview?" + KW.viz.zone(), { etag: weekTag }).then(function (res) {
        if (res.status !== 200 || !res.data) return;
        weekTag = res.etag;
        week.set(res.data.insights, res.data.trends);
        if (!shown) weekBox.scrollIntoView();
        shown = true;
      });
    }

    function mark() {
      buttons.forEach(function (b) {
        b.setAttribute("aria-pressed", b.dataset.actSince === since ? "true" : "false");
      });
    }

    function draw(data) {
      var events = data.events || [], spans = data.notWatching || [];
      list.textContent = "";
      drawRows(list, events, open, spans, (data.total || events.length) <= events.length);
      if (KW.alertRows) KW.alertRows(list, data.alerts);
      list.hidden = !list.childElementCount;
      line.classList.toggle("is-empty", !events.length);
      var total = data.total || events.length;
      line.textContent = events.length ? "In " + WINDOWS[since] + ", " +
        tally(events, data.kinds) + "." : "Nothing changed in " + WINDOWS[since] + ".";
      if (spans.length) line.textContent += " kwatch was not running for part of this time; it is marked below.";
      more.hidden = total <= events.length;
      moreText.textContent = "Showing the latest " + KW.num(events.length) + " of " +
        KW.num(total) + " changes. ";
      moreB.hidden = limit >= MAX;
      var n = data.untold || 0;
      quiet.hidden = !n;
      quietB.textContent = untold ? "Hide changes nobody was alerted about" :
        "Also show " + KW.plural(n, "change", "changes") + " nobody was alerted about";
      quietB.title = "Issues that settled on their own before kwatch alerted anyone.";
      quietB.setAttribute("aria-pressed", untold ? "true" : "false");
    }

    /* place keeps the window and the untold choice in the address. */
    function place() {
      var q = new URLSearchParams();
      if (since !== DEFAULT) q.set("since", since);
      if (untold) q.set("untold", "1");
      var s = q.toString();
      history.replaceState(null, "", "/activity" + (s ? "?" + s : ""));
      KW.rendered = location.pathname + location.search;
    }

    function load() {
      var mine = ++seq;
      readWeek().then(null, function (err) {
        console.error("kwatch: week not read", err);
      });
      return KW.api("/api/activity?since=" + since + (untold ? "&untold=1" : "") +
        (limit !== STEP ? "&limit=" + limit : ""),
        { etag: etag }).then(function (res) {
        if (mine !== seq) return null;
        if (res.status === 200 && res.data) {
          etag = res.etag;
          draw(res.data);
        }
        return res;
      });
    }

    buttons.forEach(function (b) {
      b.addEventListener("click", function () {
        since = b.dataset.actSince;
        // Kept in this browser: the next visit opens the same window
        // (KW.store survives a browser that refuses to keep it).
        KW.store.set("actSince", since);
        etag = "";
        limit = STEP;
        mark();
        place();
        pg.now();
      });
    });
    moreB.addEventListener("click", function () {
      limit = Math.min(MAX, limit + STEP * 2);
      etag = "";
      pg.now();
    });
    quietB.addEventListener("click", function () {
      untold = !untold;
      etag = "";
      place();
      pg.now();
    });
    mark();
    // A window kept from an earlier visit shows in the address too.
    if (!query.get("since") && since !== DEFAULT) place();
    return { stop: pg.stop };
  };
})();
