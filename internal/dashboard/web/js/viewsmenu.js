/* kwatch dashboard: the "Views" menu at the end of the view chips on
   the Issues page (quickviews.js draws the chips). One button opens a
   KW.popover menu: every saved view (the default marked), every quick
   view with its count, "Save current view…" and "Edit views" (View
   options). The arrow keys, Home and End move through it, Enter or
   Space picks, Escape or a click outside closes it (Escape gives the
   focus back to the button) and Tab leaves it. Styles: viewopts.css. */
(function () {
  "use strict";
  var KW = window.KW;

  /* item: one entry. it: text, count (or none), note ("default"), on
     (the view shown), title, mark (a data-* name and value). */
  function item(it, pick) {
    var li = KW.el("li", "dd-opt qv-mi");
    li.setAttribute("role", "menuitem");
    li.tabIndex = -1;
    if (it.mark) li.setAttribute("data-" + it.mark[0], it.mark[1]);
    if (it.on) li.setAttribute("aria-current", "true");
    li.appendChild(KW.icon("check"));
    li.appendChild(KW.el("span", "dd-label", it.text));
    if (it.note) li.appendChild(KW.el("span", "qv-mi-note", it.note));
    li.appendChild(KW.el("span", "dd-n", it.count === undefined ||
      it.count === null ? "" : KW.num(it.count)));
    li.title = it.title || it.text;
    li.addEventListener("click", function () { pick(it); });
    return li;
  }

  /* section: a labelled group of entries; an unlabelled one (the
     actions) only gets a line above it. */
  function section(sec, pick) {
    var li = KW.el("li", "qv-ms");
    li.setAttribute("role", "none");
    if (sec.label) {
      var h = li.appendChild(KW.el("span", "qv-mh", sec.label));
      h.setAttribute("aria-hidden", "true");
    }
    var ul = li.appendChild(KW.el("ul", "qv-mg"));
    ul.setAttribute("role", "group");
    if (sec.label) ul.setAttribute("aria-label", sec.label);
    sec.items.forEach(function (it) { ul.appendChild(item(it, pick)); });
    return li;
  }

  /* KW.viewsMenu adds the menu to box. sections() gives what it lists,
     [{label, items: [it, ...]}], read at each open so it always says
     what is true now; picking an entry runs it.run(). */
  KW.viewsMenu = function (box, sections) {
    var wrap = KW.el("div", "dd qv-menu");
    var btn = KW.el("button", "btn btn-sm qv-menu-btn");
    btn.type = "button";
    btn.setAttribute("aria-haspopup", "menu");
    btn.appendChild(KW.el("span", "", "Views"));
    btn.appendChild(KW.ddChevron());
    var pop = KW.el("div", "dd-pop qv-menu-pop");
    var list = KW.el("ul", "dd-list qv-menu-list");
    list.setAttribute("role", "menu");
    list.setAttribute("aria-label", "Views");
    pop.appendChild(list);
    wrap.appendChild(btn);
    wrap.appendChild(pop);
    box.appendChild(wrap);

    var pv = KW.popover(wrap, btn, pop, { opened: function () {
      fill();
      var first = KW.$("[role=menuitem]", list);
      if (first) first.focus();
    } });

    function pick(it) {
      pv.close(true);
      it.run();
    }

    function fill() {
      list.textContent = "";
      sections().forEach(function (sec) {
        if (sec.items.length) list.appendChild(section(sec, pick));
      });
    }

    // Enter or Space picks on key up: picking moves the focus to the
    // button, which must not take the rest of the key press as a
    // click of its own (that would open the menu again).
    var down = null;
    list.addEventListener("keydown", function (e) {
      var on = e.target.getAttribute("role") === "menuitem";
      if (on && (e.key === "Enter" || e.key === " ")) {
        e.preventDefault();
        down = e.target;
      } else if (e.key === "Tab") {
        // Back on the button, so Tab goes on from there.
        pv.close(true);
      }
    });
    list.addEventListener("keyup", function (e) {
      var it = down;
      down = null;
      if (it && it === e.target && (e.key === "Enter" || e.key === " ")) {
        it.click();
      }
    });
    KW.listKeys(list, "[role=menuitem]");
    return { el: wrap, close: function () { pv.close(false); } };
  };
})();
