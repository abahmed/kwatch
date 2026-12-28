/* kwatch dashboard: the message's own account on the issue page
   (summary.said): "Why?" shows what the alert said, line by line, and
   "What should I do?" starts with its fix and commands, so the page
   never says less than the alert. API text is set with textContent. */
(function () {
  "use strict";
  var KW = window.KW;

  function lines(inc) {
    var said = (inc.summary || {}).said;
    return (said && said.lines) || [];
  }

  function bare(x) { return String(x || "").toLowerCase().replace(/[^a-z0-9]+/g, " ").trim(); }

  /* KW.saidHas: whether the account's actions already say text. */
  KW.saidHas = function (inc, text) {
    var want = bare(text);
    return !!want && lines(inc).some(function (l) { return l.action && bare(l.text).indexOf(want) >= 0; });
  };

  /* KW.saidWhy draws the account without its actions, under the time
     it was written: counts in it are as of then. false without one. */
  KW.saidWhy = function (dd, inc) {
    var list = lines(inc).filter(function (l) { return !l.action; });
    if (!list.length) return false;
    var at = (inc.summary.said || {}).at;
    if (KW.valid(at)) {
      /* "The alert" only when a channel is known to have it. */
      var sent = !!(KW.firstAlert && KW.firstAlert(inc));
      var cap = dd.appendChild(KW.el("p", "ds-sub ds-said-at", sent ? "The alert, as of " : "As of "));
      cap.appendChild(KW.hm(at));
      cap.appendChild(document.createTextNode(":"));
    }
    list.forEach(function (l, i) {
      var p = dd.appendChild(l.code ? KW.el("pre", "ds-raw") : KW.el("p", i ? "ds-said" : "ds-why-t"));
      KW.hideMarks(l.code ? p.appendChild(KW.el("code", "ds-raw-t is-open")) : p, l.text);
    });
    return true;
  };

  /* KW.saidActions: the account's actions as {text, command}: a code
     line is the command of the words before it. */
  KW.saidActions = function (inc) {
    var out = [];
    lines(inc).forEach(function (l) {
      if (!l.action) return;
      var last = out[out.length - 1];
      if (!l.code) out.push({ text: l.text });
      else if (last && !last.command) last.command = l.text;
      else out.push({ text: "", command: l.text });
    });
    return out;
  };
})();
