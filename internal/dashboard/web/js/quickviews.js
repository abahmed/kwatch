/* kwatch dashboard: the view chips of the Issues page, in the toolbar
   after the search (their own line on a phone), and the "3 new since
   your last visit" line. At most three suggested quick views (what
   matters now: those with issues, by the order of listquery.js
   PRESETS, each with its count from the list's presetCounts), at most
   three saved views (the default, then the most recently used), then
   the Views menu (viewsmenu.js) with every view, "Save current view…"
   and "Edit views". The view shown always keeps its chip. A quick view
   only sets filters, so it shows in the address like any other
   filter; a second click on the one shown clears it ("Clear all" under
   the filters does too). issues.js builds it with
   quickViews(box, onPick, hooks). */
(function () {
  "use strict";
  var KW = window.KW;
  var LQ = function () { return KW.listQuery; };
  /* SAVED: the saved view chips shown at most; the rest are in the
     Views menu. */
  var SAVED = 3;

  function chip(text, title, cls) {
    var b = KW.el("button", "qv" + (cls ? " " + cls : ""), text);
    b.type = "button";
    b.title = title;
    b.setAttribute("aria-pressed", "false");
    return b;
  }

  function group(cls, label) {
    var g = KW.el("div", cls);
    g.setAttribute("role", "group");
    g.setAttribute("aria-label", label);
    return g;
  }

  /* barBox makes the row of view chips at the end of the toolbar (it
     stays in view; the other filters are in the Filters panel). */
  function barBox(box) {
    var bar = KW.el("div", "qv-bar");
    var fb = box.closest("[data-filterbox]");
    var tbar = fb && KW.$(".tbar", fb);
    (tbar || box).appendChild(bar);
    return bar;
  }

  /* pickSaved keeps at most SAVED of the recent views (prefs.js), the
     one shown (inUse) always among them. */
  function pickSaved(recent, inUse) {
    var out = recent.slice(0, SAVED);
    var mine = recent.filter(inUse)[0];
    if (mine && out.indexOf(mine) < 0) {
      out = out.slice(0, SAVED - 1).concat(mine);
    }
    return out;
  }

  /* quickViews fills box. onPick(view) shows a view; hooks.edit(save)
     opens View options (save: at the name of a new view). It returns
     paint(view) to draw the chips for the view shown, counts(map) for
     the list's presetCounts, and news(text, onMarkAll) for the line
     about what changed. */
  KW.quickViews = function (box, onPick, hooks) {
    var current = null, counts = null, read = false, drawn = "";
    var bar = barBox(box);
    var quick = group("qv-row", "Suggested quick views");
    var saved = group("qv-saved", "Saved views");
    bar.appendChild(quick);
    bar.appendChild(saved);
    KW.viewsMenu(bar, sections);

    function clearOf(f) {
      var next = LQ().blank();
      if (f) ["sort", "dir", "pageSize"].forEach(function (k) { next[k] = f[k]; });
      return next;
    }

    function key(f) { return LQ().search(Object.assign({}, f, { page: 1 })); }

    /* plain: a view that changes nothing (no filter, the default
       status and order): it never shows as the one in use. */
    function plain(v) {
      return !LQ().used(v) && v.status === "active" && !v.sort;
    }

    function shown(v) {
      var view = LQ().parse(v.query);
      return !!current && key(view) === key(current) && !plain(view);
    }

    function presetOf(id) {
      return LQ().PRESETS.filter(function (p) { return p.id === id; })[0];
    }

    /* pickPreset shows a quick view; the one shown is cleared. */
    function pickPreset(pr) {
      var on = LQ().matchPreset(current || LQ().blank()) === pr.id;
      onPick(on ? clearOf(current) : LQ().presetState(pr, current));
    }

    function pickView(v) {
      KW.prefs.useView(v);
      onPick(LQ().parse(v.query));
    }

    function count(id) {
      return counts && typeof counts[id] === "number" ? counts[id] : null;
    }

    function issues(n) {
      return n === null ? "" : " " + KW.plural(n, "issue", "issues") + ".";
    }

    /* drawQuick: the suggested quick views. Nothing until the first
       list is read, so the chips don't change under the reader. */
    function drawQuick() {
      var id = LQ().matchPreset(current || LQ().blank());
      var ids = read ? LQ().suggest(counts, id) : id ? [id] : [];
      // A poll with the same counts leaves the chips (and the focus).
      var sig = id + "|" + ids.map(function (p) { return p + count(p); });
      if (sig === drawn) return;
      drawn = sig;
      quick.textContent = "";
      ids.forEach(function (pid) {
        var pr = presetOf(pid), n = count(pid);
        var b = chip(pr.label, pr.title + issues(n), "qv-sug");
        b.dataset.qv = pid;
        b.appendChild(KW.el("span", "fc-n", n === null ? "" : KW.num(n)));
        b.setAttribute("aria-pressed", pid === id ? "true" : "false");
        b.addEventListener("click", function () { pickPreset(pr); });
        quick.appendChild(b);
      });
      quick.hidden = !ids.length;
    }

    /* drawSaved: the saved views kept as chips, the default marked. */
    function drawSaved() {
      saved.textContent = "";
      var list = pickSaved(KW.prefs.recentViews(), shown);
      list.forEach(function (v) {
        var b = chip(v.name + (v.isDefault ? " · default" : ""),
          "Your saved view: its filters and columns" +
          (v.isDefault ? ", opened by default" : "") + ".", "qv-mine");
        b.setAttribute("aria-pressed", shown(v) ? "true" : "false");
        b.addEventListener("click", function () { pickView(v); });
        saved.appendChild(b);
      });
      saved.hidden = !list.length;
    }

    /* sections: what the Views menu lists. */
    function sections() {
      var id = LQ().matchPreset(current || LQ().blank());
      return [{ label: "Saved views", items: KW.prefs.recentViews()
        .map(function (v) {
          return { text: v.name, note: v.isDefault ? "default" : "",
            on: shown(v), title: "Your saved view" +
              (v.isDefault ? ", opened by default" : ""),
            run: function () { pickView(v); } };
        }) },
      { label: "Quick views", items: LQ().PRESETS.map(function (pr) {
        return { text: pr.label, count: count(pr.id), on: pr.id === id,
          title: pr.title + issues(count(pr.id)), mark: ["qvm", pr.id],
          run: function () { pickPreset(pr); } };
      }) },
      { label: "", items: [
        { text: "Save current view…", mark: ["qvm", "save"],
          title: "Name the filters and columns shown now",
          run: function () { hooks.edit(true); } },
        { text: "Edit views", mark: ["qvm", "edit"],
          title: "Rename, update, delete or pick the default view " +
            "in View options",
          run: function () { hooks.edit(false); } }] }];
    }

    var line = KW.el("p", "qv-news");
    line.setAttribute("role", "status");
    line.hidden = true;
    var text = KW.el("span");
    var mark = KW.el("button", "link", "Mark all seen");
    mark.type = "button";
    line.appendChild(text);
    line.appendChild(document.createTextNode(" · "));
    line.appendChild(mark);
    box.appendChild(line);
    var onMark = null;
    mark.addEventListener("click", function () {
      if (!onMark) return;
      onMark();
      KW.announce("Marked all as seen.");
    });

    return {
      paint: function (f) {
        current = f;
        drawQuick();
        drawSaved();
      },
      counts: function (map) {
        counts = map && typeof map === "object" ? map : null;
        read = true;
        drawQuick();
      },
      news: function (words, markAll) {
        onMark = markAll;
        line.hidden = !words;
        text.textContent = words;
        var at = KW.visits && KW.visits.lastVisit();
        text.title = at ? "Your last visit: " + KW.full(new Date(at).toISOString()) : "";
      }
    };
  };
})();
