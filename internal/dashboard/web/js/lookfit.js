/* kwatch dashboard: the "Look at these first" card on the Overview
   lists every issue the server sends (up to LIMIT, overviewTop in
   overview.go), each with its why, and keeps a bounded height: the
   list scrolls inside the card once it has more than ROWS rows, its
   height that of the first ROWS rows plus the next one's first title
   line, or more when Bad releases beside it is taller.
   The scroll area (.ov-look-scroll, status.js) is a labelled region
   that takes the focus (tabindex 0) while it scrolls, so the keyboard
   scrolls it too; it never scrolls sideways. "That's everything
   happening now." (.ov-end) shows when the server sent every active
   issue (fewer than LIMIT). Refits on resize, when the rows here or
   in the card beside it change size by themselves, such as a font
   that arrives late (both rAF-debounced), and after each live update
   (KW.lookFit(card).fit(top)), keeping where the reader scrolled
   to. */
(function () {
  "use strict";
  var KW = window.KW;
  KW.LOOK_LIMIT = 8;
  var ROWS = 5;
  function scroller(card) {
    return card.querySelector(".ov-look-scroll");
  }

  /* lineEnd: from the top of row to the bottom of its first title
     line: the least of a row that is worth showing. */
  function lineEnd(row) {
    var t = row.querySelector(".ov-title") || row;
    var lh = parseFloat(getComputedStyle(t).lineHeight) || 24;
    return t.getBoundingClientRect().top - row.getBoundingClientRect().top + lh;
  }

  /* snap: a height h of the list that cuts no first title line: a cut
     inside one moves down to its end. */
  function snap(ul, rows, h) {
    var top = ul.getBoundingClientRect().top;
    for (var i = 0; i < rows.length; i++) {
      var r = rows[i].getBoundingClientRect(), from = r.top - top;
      if (h < r.bottom - top) return Math.max(h, from + lineEnd(rows[i]));
    }
    return h;
  }

  function words(card, ul, scrolls) {
    var end = card.querySelector(".ov-end");
    if (!end) return;
    end.textContent = scrolls ? KW.plural(Number(ul.dataset.total), "issue", "issues") +
      " \u00b7 scroll for more" : "That's everything happening now.";
    end.hidden = !scrolls && ul.dataset.all !== "1";
  }

  /* fit bounds the list to ROWS rows, or to the room a taller card
     beside it leaves, and puts the scroll back at top (the place
     before a redraw; else where it is). */
  function fit(card, top) {
    var box = scroller(card);
    if (!box) return;
    var keep = top === undefined ? box.scrollTop : top;
    var ul = box.querySelector(".ov-look"), rows = ul.children;
    box.style.maxHeight = "";
    if (rows.length > ROWS) {
      var from = ul.getBoundingClientRect().top;
      var h = snap(ul, rows, rows[ROWS].getBoundingClientRect().top - from +
        lineEnd(rows[ROWS]));
      box.style.maxHeight = Math.ceil(h) + "px";
      words(card, ul, true);
      // Room left under the footer: the card is stretched to the one
      // beside it, so the list takes it.
      var end = card.querySelector(".ov-end");
      var room = card.getBoundingClientRect().bottom -
        parseFloat(getComputedStyle(card).paddingBottom) -
        (card.querySelector(".ov-olds:not([hidden])") || end || box).getBoundingClientRect().bottom;
      if (room > 1) box.style.maxHeight = Math.ceil(snap(ul, rows, h + room)) + "px";
    }
    box.scrollTop = keep;
    var scrolls = box.scrollHeight > box.clientHeight + 1;
    if (scrolls) box.tabIndex = 0;
    else box.removeAttribute("tabindex");
    words(card, ul, scrolls);
  }

  KW.lookFit = function (card) {
    var frame = 0, seen = [];
    var sizes = window.ResizeObserver ? new ResizeObserver(later) : null;
    function later() {
      if (frame) return;
      frame = requestAnimationFrame(function () {
        frame = 0;
        refit();
      });
    }
    /* refit also follows the size of the list and of the one beside
       it, which a redraw may have replaced. */
    function refit(top) {
      fit(card, top);
      var pair = card.closest(".ov-pair");
      var now = [card.querySelector(".ov-look"),
        pair && pair.querySelector(".ov-rel-list")];
      if (!sizes || (now[0] === seen[0] && now[1] === seen[1])) return;
      sizes.disconnect();
      now.forEach(function (ul) { if (ul) sizes.observe(ul); });
      seen = now;
    }
    window.addEventListener("resize", later);
    if (document.fonts && document.fonts.ready) document.fonts.ready.then(later);
    return {
      /* top: where the list is scrolled now, for fit after a redraw. */
      top: function () {
        var box = scroller(card);
        return box ? box.scrollTop : 0;
      },
      fit: refit,
      stop: function () {
        window.removeEventListener("resize", later);
        if (sizes) sizes.disconnect();
      }
    };
  };
})();
