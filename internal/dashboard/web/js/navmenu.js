/* kwatch dashboard: the phone menu. Under 700 px the header is one
   row (the logo, the help and a Menu button) and the button opens a
   popover with the links (Issues with its count), the Local / UTC
   switch, the browser alerts switch and Sign out. It is KW.popover:
   Escape or a click outside closes it and Escape gives the focus back
   to the button; focus moves to the first link on open and Tab stays
   inside; choosing a link closes it. The dot of "kwatch needs a look"
   shows on the button (pages.js, KW.selfDot). The links, the switches
   and Sign out are the sidebar's own; the extra rows only pass a click
   on to the real controls, which the Settings page keeps.
   Styles: navmenu.css. */
(function () {
  "use strict";
  var KW = window.KW;
  var PHONE = window.matchMedia("(max-width: 700px)");
  var wired = null, pv = null;
  // One listener for every shell drawn: it closes the menu of the
  // shell shown now.
  PHONE.addEventListener("change", function () {
    if (pv) pv.close(false);
  });

  function row(label) {
    var r = KW.el("div", "menu-row");
    r.appendChild(KW.el("span", "", label));
    return r;
  }

  /* zone: Local / UTC. A click goes to the real switch, which redraws
     the page; the pressed one follows it. */
  function zone(box) {
    var r = row("Times");
    var sw = KW.el("div", "tz");
    sw.setAttribute("role", "group");
    sw.setAttribute("aria-label", "Show times in");
    ["local", "utc"].forEach(function (z) {
      var b = KW.el("button", "tz-b", z === "utc" ? "UTC" : "Local");
      b.type = "button";
      b.dataset.mz = z;
      b.addEventListener("click", function () {
        KW.$('[data-tz="' + z + '"]').click();
        paint();
      });
      sw.appendChild(b);
    });
    r.appendChild(sw);
    box.appendChild(r);
  }

  function alerts(box) {
    var r = row("Browser alerts");
    var b = KW.el("button", "btn btn-sm menu-ntf");
    b.type = "button";
    b.dataset.mntf = "";
    b.addEventListener("click", function () {
      KW.$("[data-ntf-toggle]").click();
    });
    r.appendChild(b);
    box.appendChild(r);
  }

  /* paint copies what the real controls say: the zone, the alerts
     switch and the cluster. */
  function paint() {
    KW.$$("[data-mz]").forEach(function (b) {
      var real = KW.$('[data-tz="' + b.dataset.mz + '"]');
      b.setAttribute("aria-pressed", real ?
        real.getAttribute("aria-pressed") : "false");
    });
    var real = KW.$("[data-ntf-toggle]");
    var b = KW.$("[data-mntf]");
    var on = !!real && real.getAttribute("aria-pressed") === "true";
    b.textContent = on ? "On" : "Off";
    b.setAttribute("aria-pressed", on ? "true" : "false");
    var c = KW.cluster;
    var p = KW.$("[data-mcl]");
    p.hidden = !c;
    p.textContent = "";
    if (!c) return;
    p.appendChild(document.createTextNode("Cluster "));
    p.appendChild(KW.el("b", "", c.label));
    if (c.nonProduction) {
      p.appendChild(document.createTextNode(" (non-production)"));
    }
  }

  function extras(menu) {
    var box = KW.el("div", "menu-extra");
    var cl = KW.el("p", "menu-cl");
    cl.dataset.mcl = "";
    box.appendChild(cl);
    zone(box);
    alerts(box);
    menu.insertBefore(box, KW.$(".who", menu));
  }

  function wire() {
    var side = KW.$(".side");
    var btn = KW.$("[data-menu-btn]");
    var menu = KW.$("[data-menu]");
    if (!side || !btn || !menu || wired === menu) return;
    wired = menu;
    extras(menu);
    // KW.popover's Tab trap counts what has a tabindex: links too.
    KW.$$("a", menu).forEach(function (a) { a.tabIndex = 0; });
    // The alerts switch says what the real one says once the browser
    // answered (its permission, the push subscription), not before.
    var real = KW.$("[data-ntf-toggle]");
    if (real) {
      new MutationObserver(paint).observe(real,
        { attributes: true, attributeFilter: ["aria-pressed"] });
    }
    pv = KW.popover(side, btn, menu, { opened: function () {
      paint();
      KW.$("a", menu).focus();
    } });
    // A wide screen shows the menu as the sidebar, hidden or not.
    btn.addEventListener("keydown", function (e) {
      if (e.key === "Escape") pv.close(false);
    });
    menu.addEventListener("click", function (e) {
      if (e.target.closest("a, [data-signout]")) pv.close(false);
    });
  }

  /* The shell is drawn once; setNav runs on every page drawn. */
  var setNav = KW.setNav;
  KW.setNav = function (current) {
    setNav(current);
    wire();
  };
})();
