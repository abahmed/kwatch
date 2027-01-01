/* kwatch dashboard: the question box of the Overview. One question, one
   short answer from kwatch's own data (POST /api/ask). Hidden until
   /api/status says the server has it. */
(function () {
  "use strict";
  var KW = window.KW;

  // The facts to pick from: the reply itself when kwatch asks back, or
  // what else may have been meant, below an answer.
  function choices(out, d, pick) {
    if (!d.choices || !d.choices.length) return;
    if (d.sure) out.appendChild(KW.el("p", "ask-else", "Or did you mean:"));
    var row = out.appendChild(KW.el("div", "ask-choices"));
    d.choices.forEach(function (c) {
      var b = row.appendChild(KW.el("button", "ask-choice",
        c.question ? c.text : c.text.charAt(0).toUpperCase() + c.text.slice(1)));
      b.type = "button";
      b.addEventListener("click", function () { pick(c); });
    });
  }

  function show(out, res, pick) {
    out.textContent = "";
    var d = res.data || {};
    if (res.status !== 200) {
      out.appendChild(KW.el("p", "ask-answer", res.status === 429 ?
        "kwatch is busy with other questions. Ask again in a moment." :
        d.error || "kwatch could not answer. Try again."));
      return;
    }
    out.appendChild(KW.el("p", "ask-answer", d.answer));
    if (d.lines && d.lines.length) {
      out.appendChild(KW.el("pre", "ask-lines", d.lines.join("\n")));
    }
    if (!d.sure) choices(out, d, pick);
    if (d.command) out.appendChild(KW.cmd(d.command));
    if (d.more) out.appendChild(KW.el("p", "ask-more", d.more));
    (d.links || []).forEach(function (l) {
      var a = out.appendChild(KW.el("a", "ulink ask-link", l.title + " →"));
      a.href = "/issues/" + encodeURIComponent(l.id);
      a.dataset.link = "";
    });
    if (d.sure) choices(out, d, pick);
  }

  KW.askBox = function () {
    var box = KW.el("section", "ask");
    box.hidden = true;
    var form = box.appendChild(KW.el("form", "ask-form"));
    var input = form.appendChild(KW.el("input", "ask-input"));
    input.type = "text";
    input.maxLength = 300;
    input.autocomplete = "off";
    input.enterKeyHint = "send";
    input.placeholder = "Ask: is anything broken?";
    input.setAttribute("aria-label", "Ask about your cluster");
    var button = form.appendChild(KW.el("button", "ask-go", "Ask"));
    form.appendChild(KW.el("span", "chip ask-beta", "Beta"));
    button.type = "submit";
    var out = box.appendChild(KW.el("div", "ask-out"));
    out.setAttribute("aria-live", "polite");
    var busy = false;
    function ask(q, as) {
      if (!q || busy) return;
      busy = true;
      button.disabled = true;
      out.textContent = "";
      out.appendChild(KW.el("p", "ask-wait", "Looking…"));
      KW.api("/api/ask?" + KW.viz.zone(), { method: "POST", body: as ? { q: q, as: as } : { q: q } })
        .then(function (res) {
          busy = false;
          button.disabled = false;
          show(out, res, function (c) {
            if (c.question) input.value = c.question;
            ask(c.question || q, c.question ? "" : c.kind);
            input.focus();
          });
        });
    }
    form.addEventListener("submit", function (e) {
      e.preventDefault();
      ask(input.value.trim());
    });
    return box;
  };
})();
