/* kwatch dashboard: what kwatch watches, for the kwatch page
   (kwatchpage.js), drawn from /api/coverage: the namespaces watched and
   left out, the kinds of objects watched and fully read, the kinds it
   can't read and why, when it finished reading the cluster, and the
   ClusterRole rules to copy for the kinds its role may not read. Also
   the plain words for why kwatch last stopped and for byte sizes. */
(function () {
  "use strict";
  var KW = window.KW;
  var SHOWN = 20;
  var REASONS = {
    permission_denied: "kwatch isn't allowed to read them (its role lacks permission)",
    cache_sync_pending: "still being read for the first time",
    cache_sync_timeout: "took too long to read",
    cache_sync_failed: "couldn't be read",
    disabled_by_config: "turned off in kwatch's settings",
    api_unavailable: "not served by this cluster",
    watch_budget_exceeded: "over the number of kinds kwatch watches",
    object_cap_reached: "too many objects to watch"
  };

  /* A refused kind kwatch's checks don't need (kube.KindGap.optional). */
  var OPTIONAL = "optional, not in kwatch's role";

  var num = function (n) { return KW.num(n); };

  /* names: up to SHOWN pills and "+N more". */
  function names(list, total) {
    var box = KW.el("div", "pills");
    (list || []).slice(0, SHOWN).forEach(function (n) {
      box.appendChild(KW.el("span", "pill mono", n));
    });
    var rest = (total || 0) - Math.min(SHOWN, (list || []).length);
    if (rest > 0) box.appendChild(KW.el("span", "pill cov-more", "+" + num(rest) + " more"));
    return box;
  }

  function section(title) {
    var s = KW.el("div", "cov-part");
    s.appendChild(KW.el("h3", "cov-h", title));
    return s;
  }

  function namespaces(ns) {
    var s = section("Namespaces");
    if (ns.all && !ns.excluded) {
      s.appendChild(KW.el("p", "", "All namespaces watched (" + num(ns.watched) + ")."));
      return s;
    }
    s.appendChild(KW.el("p", "", KW.plural(ns.watched, "namespace", "namespaces") + " watched" +
      (ns.excluded ? ", " + num(ns.excluded) + " left out" : "") + "."));
    if (!ns.all && ns.watched) s.appendChild(names(ns.watchedNames, ns.watched));
    if (ns.excluded) {
      s.appendChild(KW.el("p", "cov-sub", "Left out"));
      s.appendChild(names(ns.excludedNames, ns.excluded));
    }
    return s;
  }

  function gaps(title, list, total) {
    return listed(section(title), list, total);
  }

  /* folded: the optional kinds and the rules that would allow them,
     closed: nothing is wrong, so they are there for who looks. */
  function folded(list, total, fix) {
    var box = KW.el("details", "cov-part cov-optional");
    box.appendChild(KW.el("summary", "cov-h", num(total) + " optional " +
      (total === 1 ? "kind" : "kinds") + " kwatch doesn't need"));
    if (list.length) listed(box, list, total);
    if (fix) box.appendChild(fix);
    return box;
  }

  function listed(s, list, total) {
    var ul = KW.el("ul", "cov-gaps");
    list.slice(0, SHOWN).forEach(function (g) {
      var li = KW.el("li");
      li.appendChild(KW.el("span", "mono", g.kind));
      li.appendChild(document.createTextNode(": " + (g.optional ? OPTIONAL :
        REASONS[g.reason] || g.detail || g.reason) +
        (g.required ? ". kwatch needs this kind." : ".")));
      ul.appendChild(li);
    });
    s.appendChild(ul);
    // The real count of the kind (kindTotals), not only the list sent.
    var rest = Math.max(total || 0, list.length) - Math.min(SHOWN, list.length);
    if (rest > 0) s.appendChild(KW.el("p", "cov-sub", "+" + num(rest) + " more"));
    return s;
  }

  /* kinds: "233 watched, all of them read · 2 blocked: can't be read
     · 40 optional, not in kwatch's role", the words of the card's line
     above: the kinds it can't read are not among those watched, and
     the optional ones are left out of the default role on purpose. */
  function kinds(k, blocked, optional, perm) {
    var s = section("Kinds of objects");
    s.appendChild(KW.el("p", "", num(k.watched) + " watched, " +
      (k.synced >= k.watched ? "all of them read" : num(k.synced) + " read so far") +
      (blocked ? " · " + num(blocked) + " blocked: can't be read" + (perm ? " (permission)" : "") : "") +
      (optional ? " · " + num(optional) + " " + OPTIONAL : "") + "."));
    if (optional) {
      s.appendChild(KW.el("p", "cov-sub", "Optional kinds are ones kwatch's checks don't need, " +
        "such as custom resources. The default role (rbac.mode=least-privilege) leaves them out " +
        "on purpose. Allowing them adds a check of their status conditions."));
    }
    return s;
  }

  function draw(body, c) {
    body.textContent = "";
    var k = c.kinds || {};
    var line = c.syncedAt ? "First full read of the cluster finished " : "Still reading the cluster for the first time.";
    var head = KW.el("p", "cov-lead", line);
    if (c.syncedAt) {
      head.appendChild(KW.timeEl(c.syncedAt));
      head.appendChild(document.createTextNode(". kwatch follows changes live since then."));
    }
    if (c.discoveryComplete === false) {
      head.appendChild(document.createTextNode(" The last look for new kinds was incomplete."));
    }
    body.appendChild(head);
    var grid = KW.el("div", "cov-grid");
    grid.appendChild(namespaces(c.namespaces || {}));
    var tot = c.kindTotals || {};
    var unread = (k.unreadable || []);
    var all = Math.max(tot.unreadable || 0, unread.length), optional = Math.min(tot.optional || 0, all);
    grid.appendChild(kinds(k, all - optional, optional, unread.length > 0 &&
      unread.every(function (g) { return g.reason === "permission_denied"; })));
    var needed = unread.filter(function (g) { return !g.optional; });
    if (needed.length) grid.appendChild(gaps("Can't read", needed, all - optional));
    if ((k.unsynced || []).length) grid.appendChild(gaps("Not read yet", k.unsynced, tot.unsynced));
    if ((k.notWatched || []).length) grid.appendChild(gaps("Not watched", k.notWatched, tot.notWatched));
    body.appendChild(grid);
    var fix = rbac(k, all, all === optional);
    if (optional) {
      body.appendChild(folded(unread.filter(function (g) { return g.optional; }),
        optional, all === optional ? fix : null));
    }
    if (fix && all !== optional) body.appendChild(fix);
  }

  /* rules: the ClusterRole rules that would let kwatch read what its
     role lacks: the server's missingRules, else the rule of each kind
     it isn't allowed to read. */
  function rules(k) {
    var out = (k.missingRules || []).slice();
    if (!out.length) {
      (k.unreadable || []).forEach(function (g) {
        if (g.reason === "permission_denied" && g.rule) out.push(g.rule);
      });
    }
    return out.filter(function (r) { return r && (r.resources || []).length; });
  }

  function yaml(list) {
    var lines = ["rules:"];
    list.forEach(function (r) {
      lines.push("  - apiGroups: " + JSON.stringify(r.apiGroups || [""]));
      lines.push("    resources: " + JSON.stringify(r.resources));
      lines.push("    verbs: " + JSON.stringify(r.verbs || ["list", "watch"]));
    });
    return lines.join("\n");
  }

  /* covered: what the rules leave out, in words: the list sent is
     bounded, and kinds named like credentials get no rule. */
  function covered(k, list, all) {
    var n = list.reduce(function (sum, r) { return sum + r.resources.length; }, 0);
    if (n >= all) return "";
    var denied = (k.unreadable || []).filter(function (g) { return g.reason === "permission_denied"; });
    var noRule = denied.some(function (g) { return !g.rule; });
    return "These rules cover " + num(n) + " of the " + num(all) + " kinds kwatch can't read." +
      (noRule ? " Kinds named like credentials get no rule: kwatch never needs their contents." : "") +
      (denied.length < all ? " The others aren't listed here; rbac.mode=full covers every kind." : "");
  }

  /* rbac: the rules to add, to copy, for kinds kwatch isn't allowed to
     read; null when nothing is missing. all counts the kinds it can't
     read; optional says none of them is needed. */
  function rbac(k, all, optional) {
    var list = rules(k);
    if (!list.length) return null;
    var box = KW.el("div", "cov-part cov-rbac");
    box.appendChild(KW.el("h3", "cov-h", "Permission to add" + (optional ? " (optional)" : "")));
    box.appendChild(KW.el("p", "", "Add these rules to kwatch's ClusterRole, " +
      "or use rbac.mode=full in the Helm chart."));
    var left = covered(k, list, all);
    if (left) box.appendChild(KW.el("p", "cov-sub", left));
    var text = yaml(list);
    var snip = box.appendChild(KW.el("div", "cov-yaml"));
    snip.appendChild(KW.el("pre")).appendChild(KW.el("code", "", text));
    snip.appendChild(KW.copyButton(text, "rules"));
    return box;
  }

  function denied(c) {
    return ((c.kinds && c.kinds.unreadable) || []).some(function (g) {
      return g.reason === "permission_denied";
    });
  }

  /* ---- kwatch itself ---- */
  /* STOPPED: why kwatch's last session ended, in plain words. */
  KW.STOPPED = {
    graceful_shutdown: "normal restart", leader_handoff: "another kwatch took over",
    internal_failure: "kwatch stopped on an internal error", oom_killed: "ran out of memory",
    eviction: "evicted from its node", node_disruption: "its node was drained, shut down or removed",
    deployment_rollout: "a new version or new settings rolled out",
    api_unavailable: "could not reach the Kubernetes API",
    unknown: "unknown reason"
  };
  /* KW.stopWords: a restart's reason in plain words, the server's own
     text first (self.lastStop.text, self.restarts[].text). */
  KW.stopWords = function (r) {
    return (r && r.text) || KW.STOPPED[r && r.reason] || KW.STOPPED.unknown;
  };

  /* KW.size: bytes in words: "812 B", "4.2 MB". */
  KW.size = function (n) {
    if (!(n >= 1024)) return Math.max(0, n || 0) + " B";
    var units = ["KB", "MB", "GB"], i = -1;
    do { n /= 1024; i += 1; } while (n >= 1024 && i < units.length - 1);
    return (n >= 10 ? Math.round(n) : Math.round(n * 10) / 10) + " " + units[i];
  };

  /* KW.coverageDraw draws the coverage details (/api/coverage) into
     body: the namespaces, the kinds, the gaps and the rules to add. */
  KW.coverageDraw = draw;
  KW.coverageDenied = denied;
  KW.coverageOptional = OPTIONAL;
  /* KW.coverageBlocked: the kinds kwatch can't read that its checks
     need, from /api/status coverage totals: the optional ones, left out
     of the default role on purpose, don't count. */
  KW.coverageBlocked = function (t) {
    return Math.max(0, ((t && t.unreadable) || 0) - ((t && t.optional) || 0));
  };
})();
