/* kwatch dashboard: asking for browser alerts. Why this browser can't
   show them (blocked), the permission request (ask), and the one
   prompt shown while the reader never chose: alerts for Urgent and
   Needs attention issues are on by default, but a browser shows them
   only after the reader allows them, and asking needs a click.
   notify.js uses it. */
(function () {
  "use strict";
  var KW = window.KW;
  var box = null;

  /* blocked says why notifications can't be shown, or "". */
  function blocked() {
    if (!("Notification" in window)) {
      return KW.iosBrowserTab() ? KW.IOS_HOME :
        "This browser can't show notifications.";
    }
    if (window.isSecureContext === false) {
      return "Browser alerts need a secure (https) address.";
    }
    if (window.Notification.permission === "denied") {
      return "Browser alerts are blocked for this site. Allow them in " +
        "your browser's site settings, then try again.";
    }
    return "";
  }

  function ask(done) {
    var answered = false;
    function reply(p) {
      if (answered) return;
      answered = true;
      done(p === "granted");
    }
    // Older browsers take a callback instead of returning a promise.
    var r = window.Notification.requestPermission(reply);
    if (r && r.then) r.then(reply, function () { reply("denied"); });
  }

  function button(cls, text, fn) {
    var b = KW.el("button", cls, text);
    b.type = "button";
    b.addEventListener("click", fn);
    return b;
  }

  /* offer shows the prompt as a bar above the page content, in the
     flow so it covers nothing. onYes() asks the browser; onNo() keeps
     alerts off (kept, so the prompt is not shown again). A browser
     that can't show them gets no prompt. */
  function offer(shell, onYes, onNo) {
    close();
    if (!shell || blocked()) return;
    box = KW.el("div", "ntf-ask");
    box.setAttribute("role", "region");
    box.setAttribute("aria-label", "Browser alerts");
    box.dataset.ntfAsk = "";
    var t = box.appendChild(KW.el("p", "ntf-ask-t"));
    t.appendChild(KW.el("span", "ntf-long",
      "Turn on alerts for Urgent and Needs attention issues"));
    t.appendChild(KW.el("span", "ntf-short", "Alerts for new issues"));
    box.appendChild(KW.el("p", "ntf-ask-s",
      "You can change this any time in Settings."));
    var note = box.appendChild(KW.el("p", "ntf-ask-n"));
    note.setAttribute("role", "status");
    note.hidden = true;
    var row = box.appendChild(KW.el("div", "ntf-ask-b"));
    var yes = row.appendChild(button("btn btn-sm btn-primary", "Turn on",
      onYes));
    yes.appendChild(KW.el("span", "ntf-long", " alerts"));
    yes.dataset.ntfAskYes = "";
    row.appendChild(button("link", "No thanks", function () {
      close();
      onNo();
    })).dataset.ntfAskNo = "";
    var at = KW.$("[data-incnav]", shell) || KW.$("#main", shell);
    if (at && at.parentNode) at.parentNode.insertBefore(box, at);
    else shell.appendChild(box);
    route(location.pathname);
  }

  /* route shows the prompt on the Overview and Settings only, so it
     never pushes down an issue opened from an alert. */
  function route(path) {
    if (box) box.hidden = path !== "/" && path !== "/settings";
  }

  /* say shows why alerts did not turn on, in the open prompt. */
  function say(text) {
    if (!box || !text) return;
    var note = KW.$(".ntf-ask-n", box);
    note.textContent = text;
    note.hidden = false;
  }

  function close() {
    if (box && box.parentNode) box.parentNode.removeChild(box);
    box = null;
  }

  KW.notifyAsk = { blocked: blocked, ask: ask, offer: offer, say: say, route: route,
    close: close };
})();
