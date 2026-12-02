/* kwatch dashboard: "View options" on the Issues page. Density, what
   a bare /issues opens with (status,
   order, or a saved view) and the saved views: save, open, update
   with what is shown now, rename, delete and pick the default. The
   columns have their own panel (columns.js), which a link here opens; rows per page are under the
   table (pager.js); Local or UTC times, the theme, text size and high
   contrast are in the sidebar's Settings (settings.js).
   Everything is kept in this browser (prefs.js). */
(function () {
  "use strict";
  var KW = window.KW;
  var SORTS = [["", "Most urgent, then newest"], ["severity", "Severity"],
    ["last", "Latest activity first"], ["started", "Newest first"],
    ["duration", "Longest first"], ["repeats", "Most repeated first"],
    ["namespace", "Namespace A to Z"], ["title", "Title A to Z"]];

  function option(sel, value, text) {
    sel.appendChild(KW.el("option", "", text)).value = value;
  }

  /* viewOptions wires the popover box. hooks: view() is the view shown,
     redraw() draws it again, open(query) shows another view, saved()
     says the saved views changed, columns() opens the Columns panel. */
  KW.viewOptions = function (box, hooks) {
    var $ = function (sel) { return KW.$(sel, box); };
    var P = KW.prefs, LQ = KW.listQuery;
    var ui = KW.viewOptionsUI(box);
    var list = $("[data-vo-views]");
    var pv = KW.popover(box, ui.btn, ui.pop, { opened: function () {
      paint();
      // Into the panel, so Escape and Tab reach it; again after the
      // frame when the panel could not take the focus yet.
      var first = KW.$$("select, button, input", ui.pop)
        .filter(function (e) { return e.getClientRects().length; })[0];
      if (!first) return;
      first.focus();
      requestAnimationFrame(function () {
        if (!ui.pop.hidden && !ui.pop.contains(document.activeElement)) {
          first.focus();
        }
      });
    } });
    // The Tab trap of KW.popover counts what has a tabindex.
    KW.$$("select", ui.pop).forEach(function (e) { e.tabIndex = 0; });

    function paint() {
      var o = P.options();
      $("[data-vo-density]").value = o.density;
      $("[data-vo-status]").value = o.status;
      $("[data-vo-sort]").value = o.sort;
      views();
    }

    function views() {
      list.textContent = "";
      var all = P.views();
      $("[data-vo-none]").hidden = all.length > 0;
      all.forEach(function (v) {
        var li = KW.el("li", "vo-view");
        var open = KW.el("button", "link vo-name", v.name);
        open.type = "button";
        open.title = "Show this view";
        open.addEventListener("click", function () { use(v); });
        li.appendChild(open);
        var def = KW.el("label", "vo-def");
        var cb = KW.el("input");
        cb.type = "checkbox";
        cb.name = "view-default";
        cb.checked = !!v.isDefault;
        cb.addEventListener("change", function () {
          P.setDefault(cb.checked ? v.name : "");
          paint();
          hooks.saved();
        });
        def.appendChild(cb);
        def.appendChild(document.createTextNode("Open by default"));
        li.appendChild(def);
        var upd = action("Update view", function () { update(v); });
        upd.title = "Save the filters and columns shown now into " +
          "this view";
        li.appendChild(upd);
        li.appendChild(action("Rename", function () { rename(li, v); }));
        li.appendChild(action("Delete", function () {
          P.removeView(v.name);
          paint();
          hooks.saved();
          KW.announce("Deleted the view " + v.name + ".");
        }));
        list.appendChild(li);
      });
    }

    function action(text, fn) {
      var b = KW.el("button", "link vo-act", text);
      b.type = "button";
      b.addEventListener("click", fn);
      return b;
    }

    /* update overwrites a saved view with the filters, order, search
       and columns shown now. */
    function update(v) {
      var f = Object.assign({}, hooks.view(), { page: 1 });
      var ok = P.updateView(v.name, LQ.search(f));
      if (ok !== true) {
        saveErr.textContent = ok === "full" ?
          "Couldn't save: browser storage is full." :
          "That view is no longer saved.";
        saveErr.hidden = false;
        return KW.announce(saveErr.textContent);
      }
      saveErr.hidden = true;
      paint();
      hooks.saved();
      KW.announce("Updated the view " + v.name + ".");
    }

    function rename(li, v) {
      li.textContent = "";
      var input = KW.el("input", "vo-rename");
      input.name = "view-rename";
      input.value = v.name;
      input.maxLength = 40;
      input.setAttribute("aria-label", "New name for " + v.name);
      li.appendChild(input);
      li.appendChild(action("Save", done));
      li.appendChild(action("Cancel", paint));
      input.addEventListener("keydown", function (e) {
        if (e.key === "Enter") { e.preventDefault(); done(); }
        if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); paint(); }
      });
      input.focus();
      function done() {
        if (!P.renameView(v.name, input.value)) {
          input.setAttribute("aria-invalid", "true");
          return KW.announce("That name is empty or already used.");
        }
        paint();
        hooks.saved();
      }
    }

    /* use shows a saved view with its columns. */
    function use(v) {
      P.useView(v);
      pv.close(true);
      hooks.open(v.query);
    }

    var sortSel = $("[data-vo-sort]");
    SORTS.forEach(function (s) { option(sortSel, s[0], s[1]); });
    [["density", "density"], ["status", "status"], ["sort", "sort"]].forEach(function (p) {
      $("[data-vo-" + p[0] + "]").addEventListener("change", function (e) {
        P.set(p[1], e.target.value || undefined);
        if (p[0] === "density") hooks.redraw();
      });
    });
    var saveErr = KW.el("p", "vo-err");
    saveErr.hidden = true;
    $("[data-vo-save]").after(saveErr);
    $("[data-vo-save]").addEventListener("submit", function (e) {
      e.preventDefault();
      var input = KW.$("input", e.target);
      var f = Object.assign({}, hooks.view(), { page: 1 });
      var ok = P.saveView(input.value, LQ.search(f));
      if (ok !== true) {
        input.setAttribute("aria-invalid", "true");
        saveErr.textContent = ok === "full" ?
          "Couldn't save: browser storage is full." :
          "Give the view a name (up to 20 views).";
        saveErr.hidden = false;
        return KW.announce(saveErr.textContent);
      }
      saveErr.hidden = true;
      input.removeAttribute("aria-invalid");
      KW.announce("Saved the view " + input.value.trim() + ".");
      input.value = "";
      paint();
      hooks.saved();
    });
    $("[data-vo-cols]").addEventListener("click", function () {
      pv.close(false);
      hooks.columns();
    });
    $("[data-vo-reset]").addEventListener("click", function () {
      P.reset();
      paint();
      hooks.saved();
      hooks.redraw();
      KW.announce("View options are back to their defaults.");
    });
    /* edit opens the panel from the Views menu, the Filters panel
       first (View options sits in it); save puts the focus on the
       name of a new view. */
    function edit(save) {
      var page = box.closest(".content");
      var toggle = page && KW.$("[data-ftoggle]", page);
      if (toggle && !page.classList.contains("f-open")) toggle.click();
      pv.open();
      if (save) $("[data-vo-save] input").focus();
    }

    paint();
    return { use: use, edit: edit, stop: function () { pv.close(false); } };
  };
})();
