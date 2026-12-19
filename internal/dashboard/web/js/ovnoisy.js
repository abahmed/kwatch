/* kwatch dashboard: the "Noisiest this week" card of the Overview
   (KW.noisyCard), from insights.noisyWeek of /api/overview: at most
   five failures that caused the most messages in the last 7 days,
   each with plain evidence, advice and, only when it is safe, a setting as YAML to copy.
   Read only: nothing here changes kwatch's settings. */
(function () {
  "use strict";
  var KW = window.KW;
  var V = KW.viz;

  function item(n) {
    var li = KW.el("li", "tr-issue ov-noisy");
    var a = KW.el("a", "ulink", n.title || n.id);
    a.href = "/issues/" + encodeURIComponent(n.id);
    a.dataset.link = "";
    KW.clampTitle(li.appendChild(a));
    li.appendChild(KW.el("span", "tr-meta", n.evidence));
    li.appendChild(KW.el("span", "tr-meta", n.advice));
    if (n.setting) {
      var snip = li.appendChild(KW.el("div", "cov-yaml"));
      snip.appendChild(KW.el("pre")).appendChild(KW.el("code", "", n.setting));
      snip.appendChild(KW.copyButton(n.setting, "setting"));
    }
    return li;
  }

  /* KW.noisyCard: null when there is nothing noisy to say. */
  KW.noisyCard = function (list) {
    if (!list || !list.length) return null;
    var c = V.card("Noisiest this week", "What sent the most messages in the last 7 days. Fix the workload first; kwatch changes nothing itself.", false);
    var ol = KW.el("ol", "tr-list");
    list.forEach(function (n) { ol.appendChild(item(n)); });
    c.appendChild(ol);
    return c;
  };
})();
