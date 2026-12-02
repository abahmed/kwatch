/* kwatch dashboard: the "Look at these first" card on the Overview
   lists every issue the server sends (up to LIMIT, overviewTop in
   overview.go), each with its why, and keeps a bounded height: the
   list scrolls inside the card once it has more than ROWS rows, its
   height that of the first ROWS rows plus a little of the next, so
   the card stays about five rows tall beside Bad releases or alone.
   The scroll area (.ov-look-scroll, status.js) is a labelled region
   that takes the focus (tabindex 0) while it scrolls, so the keyboard
   scrolls it too; it never scrolls sideways. "That's everything
   happening now." (.ov-end) shows when the server sent every active
   issue (fewer than LIMIT). Refits on resize (one rAF-debounced
   listener) and after each live update (KW.lookFit(card).fit(top)),
   keeping where the reader scrolled to. */
(function () {
  "use strict";
  var KW = window.KW;
  KW.LOOK_LIMIT = 8;
  var ROWS = 5;
  /* PEEK: at most this much of the next row shows under the last
     full one, so the list reads as one that scrolls. */
  var PEEK = 24;

  function scroller(card) {
    return card.querySelector(".ov-look-scroll");
  }

  /* fit bounds the list to ROWS rows and puts the scroll back at top
     (the place before a redraw; else where it is). */
  function fit(card, top) {
    var box = scroller(card);
    if (!box) return;
    var keep = top === undefined ? box.scrollTop : top;
    var ul = box.querySelector(".ov-look"), rows = ul.children;
    box.style.maxHeight = "";
    if (rows.length > ROWS) {
      var h = rows[ROWS - 1].getBoundingClientRect().bottom -
        ul.getBoundingClientRect().top;
      box.style.maxHeight = Math.ceil(h + Math.min(PEEK,
        rows[ROWS].offsetHeight / 3)) + "px";
    }
    box.scrollTop = keep;
    var scrolls = box.scrollHeight > box.clientHeight + 1;
    if (scrolls) box.tabIndex = 0;
    else box.removeAttribute("tabindex");
    var end = card.querySelector(".ov-end");
    if (end) end.hidden = ul.dataset.all !== "1";
  }

  KW.lookFit = function (card) {
    var frame = 0;
    function later() {
      if (frame) return;
      frame = requestAnimationFrame(function () {
        frame = 0;
        fit(card);
      });
    }
    window.addEventListener("resize", later);
    if (document.fonts && document.fonts.ready) document.fonts.ready.then(later);
    return {
      /* top: where the list is scrolled now, for fit after a redraw. */
      top: function () {
        var box = scroller(card);
        return box ? box.scrollTop : 0;
      },
      fit: function (top) { fit(card, top); },
      stop: function () { window.removeEventListener("resize", later); }
    };
  };
})();
