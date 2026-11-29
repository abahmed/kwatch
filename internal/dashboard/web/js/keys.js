/* kwatch dashboard: "?" opens and closes the help beside the logo,
   which lists the keyboard keys; Esc, a click outside it or moving to
   another page closes it. "g" then a letter goes to a page: o
   Overview, i Issues, a Activity, k kwatch. The other keys
   (/, j, k) are in main.js; this file's listener runs first, so the
   letter after "g" does not also move through a list. */
(function () {
  "use strict";

  function typing(t) {
    return t && (t.isContentEditable ||
      /^(INPUT|SELECT|TEXTAREA)$/.test(t.tagName));
  }

  /* The help beside the logo and the search tips are plain popovers:
     a button [data-pop] (aria-controls names the panel) that shows or
     hides its panel. Esc or a click outside closes it and the focus
     returns to the button. */
  function panel(b) { return document.getElementById(b.getAttribute("aria-controls")); }
  function isOpen(b) { return b.getAttribute("aria-expanded") === "true"; }
  function setPop(b, on) {
    b.setAttribute("aria-expanded", on ? "true" : "false");
    panel(b).hidden = !on;
  }
  function openPop() {
    return Array.prototype.filter.call(
      document.querySelectorAll("[data-pop]"), isOpen)[0] || null;
  }

  /* closeHelp shuts the help without moving the focus. */
  function closeHelp() {
    var help = document.querySelector(".legend-b");
    if (help) setPop(help, false);
  }
  document.addEventListener("click", function (e) {
    var b = e.target.closest ? e.target.closest("[data-pop]") : null;
    Array.prototype.forEach.call(document.querySelectorAll("[data-pop]"),
      function (o) {
        if (o !== b && isOpen(o) && !o.parentNode.contains(e.target)) setPop(o, false);
      });
    if (b) setPop(b, !isOpen(b));
  });
  window.addEventListener("popstate", closeHelp);
  window.addEventListener("hashchange", closeHelp);

  var GO = { o: "/", i: "/issues", a: "/activity", k: "/kwatch" };
  var gAt = 0;
  document.addEventListener("keydown", function (e) {
    if (e.metaKey || e.ctrlKey || e.altKey || typing(e.target)) return;
    if (gAt && Date.now() - gAt < 1500 && GO[e.key]) {
      gAt = 0;
      e.preventDefault();
      e.stopImmediatePropagation();
      if (document.querySelector("[data-drawer]:not([hidden])")) return;
      closeHelp();
      if (location.pathname !== GO[e.key] && window.KW.go) window.KW.go(GO[e.key]);
      return;
    }
    gAt = e.key === "g" ? Date.now() : 0;
  });

  document.addEventListener("keydown", function (e) {
    var on = openPop();
    if (e.key === "Escape" && on) {
      setPop(on, false);
      on.focus();
      return;
    }
    var help = document.querySelector(".legend-b");
    if (!help || e.key !== "?" || e.metaKey || e.ctrlKey || e.altKey ||
        typing(e.target)) {
      return;
    }
    e.preventDefault();
    setPop(help, !isOpen(help));
    if (isOpen(help)) help.focus();
  });
})();
