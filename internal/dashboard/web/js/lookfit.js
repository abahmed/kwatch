/* kwatch dashboard: the "Look at these first" card on the Overview
   shows the top five issues (MIN), never more, whatever the height of
   Bad releases beside it: the rest are one click away ("See all").
   The server sends up to LIMIT so the card knows whether the five are
   every active issue ("That's everything happening now."). Refits on
   resize (one rAF-debounced listener) and after each live update
   (KW.lookFit(...).fit()). */
(function () {
  "use strict";
  var KW = window.KW;
  KW.LOOK_LIMIT = 8;
  var MIN = 5;

  function setShown(rows, n) {
    for (var i = 0; i < rows.length; i++) rows[i].hidden = i >= n;
  }

  /* fit: the first MIN rows, never more: the top five are what to
     act on, and "See all" opens the rest. "That's everything" shows
     when the five are every active issue. */
  function fit(pair, card) {
    var ul = card.querySelector(".ov-look");
    if (!ul) return;
    var rows = ul.children, end = card.querySelector(".ov-end");
    setShown(rows, MIN);
    if (end) end.hidden = !(rows.length <= MIN && ul.dataset.all === "1");
  }

  KW.lookFit = function (pair, card, rel) {
    var frame = 0;
    function later() {
      if (frame) return;
      frame = requestAnimationFrame(function () {
        frame = 0;
        fit(pair, card, rel);
      });
    }
    window.addEventListener("resize", later);
    if (document.fonts && document.fonts.ready) document.fonts.ready.then(later);
    return {
      fit: function () { fit(pair, card, rel); },
      stop: function () { window.removeEventListener("resize", later); }
    };
  };
})();
