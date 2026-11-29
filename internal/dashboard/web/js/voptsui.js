/* kwatch dashboard: the markup of the "View options" popover on the
   Issues page: a button and the panel it opens (a plain popover, not a
   fold). Every option sits in the panel: density, what a bare /issues
   opens with, the order, the link to Columns, the saved views (save,
   open by default, update, rename, delete) and "Reset to defaults".
   viewopts.js wires it. Styles: viewopts.css. */
(function () {
  "use strict";
  var KW = window.KW;

  function attrs(e, map) {
    Object.keys(map).forEach(function (k) { e.setAttribute(k, map[k]); });
    return e;
  }

  function button(cls, text, flag) {
    var b = attrs(KW.el("button", cls, text), { type: "button" });
    if (flag) b.setAttribute(flag, "");
    return b;
  }

  /* pick: a labelled select; opts is [value, text] pairs, or none when
     viewopts.js fills it. */
  function pick(text, flag, opts) {
    var label = KW.el("label", "", text);
    var sel = attrs(KW.el("select"), { name: "vo-" + flag });
    sel.setAttribute("data-vo-" + flag, "");
    (opts || []).forEach(function (o) {
      sel.appendChild(KW.el("option", "", o[1])).value = o[0];
    });
    label.appendChild(sel);
    return label;
  }

  function saveForm() {
    var form = KW.el("form", "vo-save");
    form.setAttribute("data-vo-save", "");
    var input = attrs(KW.el("input"), { type: "text", name: "view-name",
      maxlength: "40", placeholder: "Name this view", autocomplete: "off",
      "aria-label": "Name for this view" });
    var go = KW.el("button", "btn btn-sm", "Save this view");
    go.type = "submit";
    form.appendChild(input);
    form.appendChild(go);
    return form;
  }

  function foot() {
    var p = KW.el("p", "vo-foot");
    p.appendChild(button("link", "Reset to defaults", "data-vo-reset"));
    p.appendChild(KW.el("span", "muted small", "Kept in this browser only."));
    return p;
  }

  /* KW.viewOptionsUI fills box and returns its button and panel. */
  KW.viewOptionsUI = function (box) {
    var btn = button("btn btn-sm vopts-btn", "View options");
    btn.setAttribute("aria-haspopup", "dialog");
    var pop = attrs(KW.el("div", "vopts-pop"), { role: "dialog",
      "aria-label": "View options" });
    var grid = KW.el("div", "vo-grid");
    grid.appendChild(pick("Density", "density", [
      ["comfortable", "Comfortable"], ["compact", "Compact"]]));
    grid.appendChild(pick("Issues opens with", "status", [
      ["active", "Active"], ["resolved", "Resolved"], ["all", "All"]]));
    grid.appendChild(pick("Order", "sort"));
    pop.appendChild(grid);
    var note = KW.el("p", "vo-colsnote",
      "Which columns show, their order and width: ");
    note.appendChild(button("link", "Columns", "data-vo-cols"));
    pop.appendChild(note);
    pop.appendChild(KW.el("h3", "vo-h", "Saved views"));
    pop.appendChild(saveForm());
    var none = KW.el("p", "muted small", "No saved views yet. A saved " +
      "view keeps the filters, search, order and columns.");
    none.setAttribute("data-vo-none", "");
    pop.appendChild(none);
    pop.appendChild(attrs(KW.el("ul", "vo-views"), { "data-vo-views": "" }));
    pop.appendChild(foot());
    box.appendChild(btn);
    box.appendChild(pop);
    return { btn: btn, pop: pop };
  };
})();
