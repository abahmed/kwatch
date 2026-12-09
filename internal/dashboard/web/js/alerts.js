/* kwatch dashboard: Alertmanager alerts. A source chip beside the level
   when an alert reported the issue, a "Prometheus alerts" group in the
   evidence, and the rows of alerts that named no workload on the
   Activity page. Every string from the API is set with textContent. */
(function () {
  "use strict";
  var KW = window.KW;

  var TIP = "This problem was reported by your Prometheus Alertmanager. " +
    "kwatch added the cause.";
  var MAX_SUMMARY = 160;

  /* KW.sourceChip: "Alertmanager" or "Alertmanager + kwatch" as text
     (never colour alone), or null for an issue kwatch found alone. */
  KW.sourceChip = function (item) {
    if (!item || (item.source !== "alertmanager" && item.source !== "both")) return null;
    var c = KW.chip("c-source", item.source === "both" ? "Alertmanager + kwatch" :
      "Alertmanager", TIP);
    c.tabIndex = 0;
    c.setAttribute("aria-label", c.textContent + ". " + TIP);
    return c;
  };

  function when(a) {
    var iso = a.status === "resolved" && a.endsAt ? a.endsAt : a.startsAt;
    return (a.status === "resolved" ? "resolved " : "firing since ") +
      (iso && KW.valid(iso) ? KW.hm(iso).textContent : "");
  }

  function alertRow(a) {
    var row = KW.el("div", "al-row");
    row.appendChild(KW.el("span", "al-name mono", a.alertname));
    if (a.severity) row.appendChild(KW.el("span", "al-sev", a.severity));
    row.appendChild(KW.el("span", "al-when", when(a)));
    if (a.summary) {
      var s = KW.el("span", "al-sum", a.summary.length > MAX_SUMMARY ?
        a.summary.slice(0, MAX_SUMMARY - 1) + "…" : a.summary);
      s.title = a.summary;
      row.appendChild(s);
    }
    if (a.generatorHost) {
      /* Shown as a host only: kwatch never opens the alert's own URL. */
      var h = KW.el("span", "al-host mono", a.generatorHost);
      h.setAttribute("aria-label", "Alert " + a.alertname + " came from " + a.generatorHost);
      row.appendChild(h);
    }
    return row;
  }

  /* addGroup puts "Prometheus alerts" above the other evidence. */
  function addGroup(root, inc) {
    var host = KW.$("[data-evidence]", root);
    var old = KW.$("[data-alerts-group]", host);
    if (old) old.remove();
    var alerts = inc.alerts || [];
    if (!alerts.length) return;
    var sec = KW.el("section", "ev-sec");
    sec.dataset.alertsGroup = "";
    var head = KW.el("h3", "ev-title", "Prometheus alerts");
    sec.appendChild(head);
    var body = sec.appendChild(KW.el("div", "ev-body al-list"));
    alerts.forEach(function (a) { body.appendChild(alertRow(a)); });
    host.insertBefore(sec, host.firstChild);
    host.hidden = false;
    var why = KW.$('[data-fold="why"]', root);
    if (why) why.hidden = false;
  }

  var evidence = KW.evidence;
  KW.evidence = function (root, inc) {
    evidence(root, inc);
    addGroup(root, inc);
  };

  var render = KW.renderIncident;
  KW.renderIncident = function (root, inc) {
    render(root, inc);
    var chips = KW.$("[data-chips]", root);
    var old = KW.$(".c-source", chips);
    if (old) old.remove();
    var c = KW.sourceChip(inc);
    if (c) chips.appendChild(c);
  };

  /* KW.alertRows: the Activity rows of alerts that found no workload.
     They have no issue to link. */
  KW.alertRows = function (list, alerts) {
    (alerts || []).forEach(function (a) {
      var li = list.appendChild(KW.el("li", "act-alert"));
      li.appendChild(KW.el("span", "act-at")).appendChild(KW.hm(a.at));
      li.appendChild(KW.el("span", "act-line", a.kind + " · " + a.alertname +
        " · " + a.reason));
    });
  };
})();
