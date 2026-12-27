# Dashboard UI notes

Implementation notes for the embedded dashboard UI in
`internal/dashboard/web` (plain HTML, CSS and JavaScript, no build step,
strict CSP, nothing loaded from elsewhere). The published user guide stays
on [kwatch.dev](https://kwatch.dev/docs).

## Layout and reading order

The UI is written for a junior engineer on call and a busy SRE alike:
the first thing on each page says what is wrong in one sentence, the key
details sit right under it, and the rest waits behind a click or a tab.

- **Sidebar**: **Overview** (`/`, the landing page), **Issues**
  (`/issues`, with the count of active issues),
  **Activity** (`/activity`) and **kwatch** (`/kwatch`). The old `/insights` page is
  part of the Overview now; its address redirects to `/`. The old
  `/releases` page is part of the issues now ("Releases" below); its
  address redirects to `/issues`. Pages of prose are 1000px wide at most
  (`--max-app`, the brand's); the Issues table is wider (`--max-table`,
  90rem).
  The **sidebar dot** beside "kwatch" (`js/pages.js`, `KW.selfDot`)
  shows when kwatch itself needs a look: alerts failed to send in the
  last hour, alert links are off, it is still starting, it can't read
  pod logs or some kinds, or its last check is late. Every page reads
  `/api/status` and `/api/kwatch` once a minute for it; the tooltip and
  the screen-reader text list the reasons. Under the links: browser
  notifications, the Local / UTC switch and sign out.
- **Old addresses** keep working: the server (and the page, for Back to
  an old history entry) sends `/status` to `/`, `/resolved?…` to
  `/issues?status=resolved&…`, and `/` with list filters (`q`,
  `severity`, `namespace`, `state`, `age`, `since`, `sort`, `dir`,
  `group`, `kind`, `acked`, `status`, `offset`, `limit`, `page`,
  `pageSize`) to `/issues?…` with the same query, so bookmarks and links
  pasted in chat open the same list. An issue stays at `/issues/<id>`.
- **Every page** has the same head: the page name as the heading (the
  sidebar's word), one muted line of what it answers, and on the
  live pages "Live · updated just now" (see "Live push").
- **Phones** (under 700 px wide): the header is ONE compact row (at
  most 64 px): the logo, the help and a "Menu" button (`js/navmenu.js`,
  `navmenu.css`). The button opens a popover (`KW.popover`, not a
  fold) with the links (Issues with its count), the cluster name in
  full, the Local / UTC switch, the browser alerts switch (both pass a
  click to the real controls the Settings page keeps) and Sign out.
  Focus moves to the first link on open, Tab stays inside, Escape or a
  click outside closes it (Escape returns the focus to the button),
  choosing a link closes it. KW.popover traps Tab and takes Escape
  only while open: on a wide screen the closed menu is the sidebar,
  which Tab leaves and Escape passes through. The menu's alerts switch
  repaints when the real switch changes (the browser's permission or
  push answer), not after a fixed wait. The cluster's name shows in the row,
  wrapping onto a second line rather than being cut ("unnamed cluster"
  whole; a longer name ends in "…" after two lines, the menu has it
  whole). The alerts bar's "Turn on alerts" and "No thanks" each stay
  on one line. The red dot of "kwatch needs a look" shows on the Menu
  button. The Issues filters (search, pickers, severity chips) sit
  behind one "Filters (2)" button, so rows show on the first screen;
  the view chips and the Views menu end the search row (their own line
  under the search box on a phone). No
  page scrolls sideways at 390 px. The wide screen keeps the sidebar.
- **Formats** (`js/core.js`), the same on every page and in
  notifications: one number format (`KW.num`: "4,812"; numbers in
  tables are right-aligned, `.num`), one object format (`KW.obj`:
  "deployment/service-b-api", the namespace shown on its own, "whole
  cluster" without one), one clock format (`KW.hm`: "14:02",
  "yesterday 14:02" or "12 Oct, 14:02", the exact time in both zones
  with seconds in the tooltip), one duration format (`KW.lasted`:
  "12 min", "3 h 10 min", "2 days"; "for 3 h" while it goes on) and one
  way to cut a long issue title (`KW.clampTitle`: two lines, the whole
  title in the tooltip; the issue page shows it whole).
- **Chips**: severity is a filled chip (`KW.severityChip`), state an
  outlined one (`KW.stateChip`), "Acknowledged" an outlined muted one.
  "Settled before alerting" and "Stopped watching" are small muted
  labels, never a severity color.
- **Empty states** read plainly, in one muted sentence inside the card
  or box that would hold the data ("No node has an active issue.",
  "Nothing changed in the last hour.", "A quiet week: nothing opened
  or resolved."); a chart with nothing to draw is not drawn.

Visible words replace internal terms; the JSON field names do not change:

Urgent wording (`terms.js`): only a pager-kind channel reaches an
on-call person. `KW.hasPager` reads the channel kinds `/api/status`
reports (`perChannelHealth[].kind` and `kwatch.delivery[].kind`:
`chat`, `pager`, `email`, `other`, from `channelKind`); `KW.selfDot`
calls `KW.setPager` on every status read, which sets the urgent level,
tooltip, the Overview number's label and hint, the day-by-day chart's
key, column and tooltips (`KW.TERMS.urgent`) and the help legend
(`[data-legend-urgent]`). Until the status is read the words claim no
pager ("Sent as urgent"). Messages keep their own wording.

| API value | Shown as | Tooltip |
|:--|:--|:--|
| `severity: page` | Urgent | Alert level: alerted the on-call person when a pager is connected, else sent as urgent (`KW.setPager`, below) |
| `severity: notify` | Needs attention | Alert level: sent a message |
| `severity: digest` | Low | Alert level: in the daily summary |
| `severity: silent` | Quiet | Alert level: not sent |
| `state` | Confirming, Happening now, Keeps coming back, Looks better, Resolved (`KW.STATE`, see "Issues table") | |
| `untold` on a settled issue | Settled before alerting | It recovered while kwatch was still confirming it, so no alert went out |
| `stoppedTracking` | Stopped watching | kwatch stopped watching this issue while it was still failing |
| `rootCause`, `summary.why` | Why (on the issue page), Likely cause | kwatch's best guess |
| `ackedBy`, `acked` | Acknowledged | acknowledged with the annotation: the object that carries it (the detail's `ack.since` says since when kwatch saw it) |
| correlation | What the checks agree on | |

**Settled before alerting** (`KW.UNTOLD`, `KW.isUntold`): an issue
whose `untold` is set and that is no longer confirming or failing
(resolved or looking better) recovered before kwatch told anyone. It
shows as a small muted label after the title on Issues rows and in
Activity, beside the severity on the issue page and in the drawer, as
the stepper's line "Settled before alerting — nobody was told." (the
steps between Confirming and Resolved are marked skipped, not passed),
and in "Who was told": "Nobody was told: it settled before alerting."
A confirming issue carries `untold` too (nobody was told yet); it reads
as Confirming, not as settled. The Overview never counts
these as pages: their numbers come from the server, which leaves untold
openings out of `paged` and of the urgent counts.

## Overview

`/` (`js/status.js`, from `/api/overview` and `/api/status`) answers
"is anything broken right now, and what do I look at first", top to
bottom:

1. **Notices**, only when someone must act (`KW.selfNotices`, shared
   with the kwatch page): "kwatch is loading what it knows" with a bar
   of the kinds read (from `self.startup`, until `startup.done`) and
   "This page updates by itself.", shown only while there is no data
   yet (no issue to list), "kwatch hasn't
   checked your cluster in a while", "Alert links are off" with
   `dashboardLinks.text`, and "2 alerts failed to send in the last
   hour" (`failedSendsLastHour`). Each links to the kwatch page.
2. **Status tile**: one sentence: "37 issues happening now · 2 urgent",
   "All clear · nothing is failing", "kwatch is loading what it knows", or while kwatch can't be reached "Can't reach kwatch · last
   known at 19:44" (see "When kwatch can't be reached"); the
   tile is a `--failing-bg` panel with a 1px `--line` border, the
   sentence in `--text` and a small marker: red with an urgent issue,
   amber with others, green when clear, with the freshness line (and, on
   a phone, a **Refresh** button beside "Live").
3. **Severity bar**: the active issues by alert level (`counts`) as one
   bar that starts at 0 and spans their total, with a key that gives
   each level's word and number ("Urgent 2 · Needs attention 9 · Low
   26", Quiet only when there are some). A segment or key opens the
   Issues table at that level (`/issues?status=active&severity=page`).
4. **Look at these first** (left) beside **Bad releases and recent
   changes** (right, 3:2, from 1100 px wide; its subtitle gives the
   window, "Releases of the last 24 hours that went wrong, …", the
   hours being `releases.windowHours`; one under the
   other below, and the issues take the whole row when there is no bad
   release): every issue sent (`lookFirst`, up to eight: urgent and
   not acknowledged first, then the newest) in a list that scrolls
   inside the card after about five rows, each with its
   severity and state chips, the title, one muted line of why
   (`lookFirst[].why`, the Issues rows' why), where (the object only
   when the title does not name it), and how long it has been going
   on, "Acknowledged" when someone did. "See all 37 issues →" opens
   the Issues table. The urgent count is the tile's alone: there is no
   "+N more urgent" line.
   Every release row links somewhere: to `wrong[].issue` (the issue it
   opened, resolved or not: the one the release watch linked, else the
   first issue on the same workload that opened from a minute before
   to `matchMinutes` (30) after it, `release_issues.go`), else to the
   workload's issues (`namespace`, `kind`, `q`) with "No issue on api
   opened in the 30 minutes after it." A resolved issue adds "Its
   issue is resolved."
5. **The week in one line** (`KW.weekLine`): "This week: 40 alerted ·
   0 resolved · 10 sent as urgent · 3 settled on their own · Based on
   5 of 7 days · The week in detail →", the link opening
   `/activity#week`. "settled on their own" shows when some did, and
   "Based on 5 of 7 days" only when kwatch was not running the whole
   week. The whole "This week" part below (its
   numbers, the settled and watching lines, Day by day, Top causes,
   Where the trouble is, Kept coming back, Nodes) moved to the
   **Activity** page, under the changes (`KW.activityWeek`, read from
   `/api/overview` and read again as the Overview was: on live changes
   and every 20 s, with its ETag); nothing of it was dropped.

   **This week** (on Activity; `js/ovinsights.js`, `js/trends.js`,
   from `/api/insights` and `/api/trends`), kept short on purpose:
   - four numbers, all over the issues someone was alerted about:
     **Alerted** (opened minus settled on their own, with "4 more than
     last week" from `previousWeekAlerted` when known), **Resolved
     this week** (`resolvedAlerted` per day; "alerted issues, incl. ones
     opened earlier", so it may be more than Alerted), **Alerted the
     on-call person** (without a pager **Sent as urgent**, with the
     hint "No pager is connected, so urgent issues go to chat only.")
     and **Median time to resolve an alerted issue**
     (`resolveAlerted`, "over the alerted issues resolved this week":
     no count of its own, since `resolvedIn` counts exactly the
     resolves `resolvesTold` counts, superseded issues left out of
     both; `TestWeekResolvedCountMatchesTheMedianCount`); an older server without those
     fields gives the plain counts. The settled-on-their-own line under
     them is the side note;
   - **Day by day**: a column chart per day: opened (its paged part at
     the bottom) and resolved, each column labeled with its number
     (thousands separated; no "0" labels), all from 0 on one scale,
     with a key. The labels are measured once drawn (`thinLabels`):
     when any two touch (a phone, 4-digit counts) only the opened ones
     stay, and when those still touch none do; the tooltips and the
     table keep every number (`TestBrowserWeekLabelsNeverOverlap`).
     **Chart | Table** in the card's header switches between two views
     of the same numbers (a view switch, not a fold: nothing is
     hidden that the other view does not show). The table has the
     same numbers, with a "Settled before alerting" column when
     there are any (`untold` of the `/api/insights` day when it carries
     one, else of the `/api/trends` day with the same date). A quiet
     week says "A quiet week: nothing opened or resolved.";
     a day kwatch was not running for 15 min or more (`offSeconds` of
     `seconds`, the day so far; `js/offtime.js` `KW.dayOff`) is
     hatched (`viz-off`, lighter `viz-off-part` for part of a day),
     with "6 h off" under its name ("off" for a whole day, and "not
     running" across it when it fits), in its tooltip and the chart's
     label, in the key ("kwatch not running") and in a "kwatch not
     running" column of the table ("All day", "6 h"). A week with days
     off is never "quiet": the chart stays, with "Nothing opened or
     resolved while kwatch was watching." The numbers above add
     "Based on 5½ of 7 days of watching: kwatch was not running for
     ..." (`.ov-watching`, `KW.weekOff`, to the half day).
     `TestBrowserWeekChartMarksDaysKwatchWasOff` checks it at 390 and
     1440;
   - **Top causes** (`causes`) beside **Where the trouble is** (the
     namespaces with active issues by level, with how many issues each
     opened this week: the tile's `week`, sent for every tile, so a
     namespace outside the trends' top five says "0 opened this week"
     rather than nothing), five rows each, with a link to the rest.
     Each card has its own key, and a colour means one thing on all of
     them: a level's colour is that level, `s-open` is "Opened this
     week" (as in Day by day; Top causes is one bar of it, its active
     count in words), `s-done` the rest of a count that is not a
     level ("Other levels" on the nodes card), striped so it never
     reads as Low's solid grey;
   - **Noisiest this week** (`js/ovnoisy.js`, from
     `insights.noisyWeek`): up to five failures that caused the most
     messages in 7 days, each with its issue link, one line of
     evidence, one line of advice (always fix the workload first) and,
     only when safe, the YAML to paste, in the same copyable block as
     the coverage rules. It is read only (it says
     kwatch changes nothing itself) and is left out when empty and on
     Community;
   - **Kept coming back** beside **Nodes with the most issues**
     (`nodes`), cards like the others, each only when it has
     something to show. Nothing on the Overview is folded away.

Two quiet additions (`js/paging.js`): while `scalingHold` is set the
status tile adds "Paging held while the cluster scales · until ~14:20"
(`expectedEnd`, in the chosen zone; the tooltip has since when). The
server sends no `scalingHold` for a non-production cluster: nothing
pages there, so nothing is held. At the bottom of the "Look at these
first" card one muted line, "3 old problems not shown in the issues
(already failing for 30+ days when kwatch first saw them)", and under
it every one of `oldProblems.items` (kind · namespace/name, what is
wrong, "for about 2 years"; never behind a fold or "Show all"), and
"+10 more problems not shown." when `count` is more than the items
sent. The number of days is `oldProblems.days`
(the configured `oldProblemDays`); without it the line says "already
failing for a long time when kwatch first saw them". The ages use the words
of the issue's "Lowered to Low" line (`spokenDays` in
`internal/incident/old_problem.go`): "about a year" from 365.25 days.
The line is left out when `oldProblems.count` is 0 or absent. An issue
made only of old problems (one opened before the rule, or restored
from the state file) is closed without a message and its objects move
to this list; its timeline ends "Moved to old problems".

"Show all N" is remembered across redraws the way the open fold is:
`KW.objectList` marks the expanded list (`data-all`) and the caller
reads the mark before it empties the box, here and in "Objects left
behind" on the issue page. That list has one row per object (an object
with several failures names them all in one row), so
`leftoverObjects`, the rows and the cap of 100 all count objects.

Cards carry a title only, and a card with nothing to show is left out.
kwatch's own health is on the kwatch page and the change feed on
Activity.

### Overview layout rules

- **Reading order**, the same at every width: the verdict tile (is the
  cluster OK?), then what to act on (Look at these first beside Bad
  releases), then the week in one line. On Activity, under the
  changes: the week (four numbers, the settled line, Day by day), then
  "Patterns this week" (Top causes beside Where the trouble is, Kept
  coming back beside Nodes with the most issues).
- **One grid**: `.pgrid` is two equal columns with one 16px gap; the
  act pair is 3:2 from 1100px with the same gap. Cards in a row
  stretch to the same top and bottom (`align-items: stretch`); a lone
  card, or the odd last one, spans the row. Below 700px everything is
  one column in the same order. `TestBrowserOverviewCardsShareTheirRow`
  checks at 1440 that cards side by side share their bottom edge
  (within 1px), and at 1440, 2000 and 390 that nothing is folded
  (`details`) and nothing scrolls sideways.
- **Look at these first scrolls in place** (`js/lookfit.js`): the
  server sends up to eight issues (`overviewTop`) and the card lists
  them all, at every width. The list (`.ov-look-scroll`) is as tall as
  its first five rows plus a little of the sixth, and scrolls inside
  the card, never sideways, so the card stays about five rows tall
  whatever comes in. It is a labelled region (`role="region"`,
  `aria-label`) that takes the focus (`tabindex="0"`) while it
  scrolls, so the keyboard scrolls it too. A live update redraws the
  rows and keeps where the reader scrolled to. When the server sent
  fewer than eight (every active issue), "That's everything happening
  now." sits at the card's bottom (`.ov-end`). On a phone the issue
  cards use tighter spacing so more fit on screen.
- **One card header** (`V.head`, `V.card(title, note, wide, action)`):
  the title (`h2.pcard-h`) with an optional action on its right ("See
  all →", or the Chart | Table switch), then one muted line saying
  what the card counts. Every card has "See all →" to the Issues view
  it summarises; every row is a link (an issue, or the filtered list).
  A card's footer ("+2 more namespaces") sits at its bottom. Look at
  these first and Bad releases are cards too, their rows edge to edge
  under the header.
- **Visuals that answer a question**: stat tiles are a plain label,
  the number (tabular) and one line; Alerted adds "▲ 9 more than last
  week" in the failing colour (more alerts is worse) or "▼ 3 fewer"
  in the success colour, the arrow and words saying it before the
  colour. Ranked lists are bars on one scale; severity colours only
  ever mean severity, each card with its key; counts are right
  aligned with tabular figures.
- **Phone**: one column, the same order, touch targets 44px on a
  coarse pointer (keys, names, links, the Chart | Table buttons).

## Issue page

`/issues/<id>` (`js/detail.js`, `incpanel.js`, `incwhy.js`,
`share.js`, `inclinks.js`, `lastlook.js`, and the section modules) puts
the header card on top, always shown, and everything else in six
tabs right under it: Summary first, then Timeline, Proof, Impact,
Alerts and Details. The card holds only the header (chips, short title,
where and since when, the whole title when it was cut, Copy summary and
Copy link); the questions, the stepper and the notes row are the
Summary tab, "What kwatch found" is the first section of Proof (Why?
already says the cause and the candidates' verdict in two plain
sentences, `KW.checkVerdict`: "Likely the external endpoint db:5432.
Cluster DNS is fine: db resolves from kwatch …", and its "See all
proof →" opens it; the summary links to Proof once, so "What should I
do?" adds "See what kwatch found in Proof →" only when Why? has no
link), and "Who was alerted?" is the top
of the Alerts tab. Times are hh:mm; the seconds are in the tooltips.

**The header** (`.ds-head`): one row of the severity chip ("Was Urgent"
once resolved; an issue that settled on its own shows its level greyed,
`KW.settledChip`, beside "Settled on its own") and the state chip ("Happening now", "Resolved",
"Stopped watching", `KW.issueStateChip`), the "Settled before alerting"
label when it applies, and on the right Copy summary and Copy link;
the short title (`KW.issueHeading`, the lists' rule) as the `h1`; one
line (the object left out when the heading names it already, as on
the Issues rows; the whole place in the line's tooltip):
"shop · deployment/service-b-api · for 40 min (since 03:28) ·
failed again 2 times", or "lasted 12 min, resolved 14:02" on a resolved
issue, then what the state means ("users are still served by the old
version"); and, only when the heading had to shorten the title, one
description line in body text: the whole title (`fullTitle`). A whole
title that only adds "in <namespace>" counts as the same (both sides
are compared without it), so "Deployment app in service-a" under the heading
"Deployment app" shows no line. There is no "Full title" fold. Long
names wrap anywhere (`overflow-wrap: anywhere`), so a node or pod name
never runs off a phone. When kwatch stopped watching an
issue while it was still failing, a prominent "Stopped watching: not
fixed" banner sits above the card and says whether a container still
crashed or it was short of replicas.

**Why the level** (`js/paging.js`, `KW.levelNote`): one line under the
severity chip, only when kwatch held the page while the cluster scales
(`why.pagingHeldReason`) or lowered or capped the level
(`why.alertLevelReason` starting "Lowered to", "Not paged" or "… instead
of …"): its first sentence, the whole in the tooltip. A held page adds
" · until ~14:20" (`why.pagingHeldUntil`, Local/UTC aware), and "Who was
alerted?" says "Nobody was alerted yet: the page is held while the
cluster scales, until ~14:20". Before both, `why.unverifiedReason`
("kwatch can't verify this right now: …", `incident.Manager.Unverified`:
a finding held 10 minutes over a kind kwatch cannot read) takes the
line while the issue is open. Any other level
reason is only in the Alerts tab ("Why you got this alert").

**Objects left behind**: an issue that groups the objects a removed or
stopped controller left behind (`leftoverObjects`, `leftovers`) says
"12 objects left behind · See which →" in "What's wrong?", which opens
the first section of the Impact tab: one line per object (kind ·
namespace/name, then what is wrong, the reason in the tooltip), the
first ten shown and "Show all 12" for the rest (the detail lists 100 at
most; "+N more objects not shown" past that).

**The stepper** (`summary.stage`): Confirming → Happening now → Looks
better → Resolved, the current step marked with "since 03:29"; it says
"Keeps coming back" on a flapping issue and "Stopped watching" in place
of Resolved. One line under it says what that means ("kwatch is
checking it's real before it alerts anyone.", "It stopped failing 2 Nov,
18:50.", "Settled before alerting — nobody was told."), and while a
timer runs, why it is still open ("Closes after 3 min healthy").

**The notes row**: one muted line of short notes, each at most one line
with an icon and its full text in the tooltip: Caused by (a link to the
issue that causes this one) and "Can't see it right now" (`why.cannotSee`)
come first and stay in full ink; then "Acknowledged 04:00 by
kubectl-annotate" (the note in the tooltip), "Secrets hidden" (a part
shows `[redacted]`), "Moved into" / "Includes earlier issues" links,
"3 things changed since you last looked (12:05)" and "Some text
shortened" (`truncated.texts`). The row hides when there is no note.

**The five summary rows** (from `summary`, see "Issue summary"):

| Row | Shows |
|:--|:--|
| What's wrong | `what`, one plain sentence |
| Why | `why.text`, with the **confidence meter**: three steps and a word, never color alone (High confidence 3 of 3, Likely 2, Possible 1; the tooltip says what it means). Without a cause: "Cause not found yet." and, from `summary.why.checked` (`incident.RuledOutOf`, `summary_checked.go`), "kwatch checked:" with a list of only what it checked for this issue and found fine, then what it could not check ("kwatch cannot read pod logs here."); a possible cause gets the same list as "Also ruled out:"; nothing checked shows no list and falls back to the old count line (`KW.checkedText`) |
| Proof | up to three pieces of `proof`, strongest first, each with an icon, its kind ("Health check", "Log", "Exit", "Scheduler", "Endpoints", "Change", "Node", "Event"), the short text, "×41" when repeated and the time, then the raw value in monospace with its own Copy (click or Enter shows it all) |
| What to do | the first fix step and its copyable command, then "2 more steps →" (opens them in Details) or the runbook link |
| Who was told | one line per channel, pagers first, each with a mark and a word ("paged · still open", "page failed", "sent", "sending, will retry") and the time; "Every message and why it failed →" opens it in Alerts. Without a message: why nobody was told ("Nobody was told: it settled before alerting.", "Low issues wait for the daily summary." …) |

What's wrong? starts with `summary.users` (bold; in the failing colour
when users are affected) and, after the sentence, `summary.grouped`
(its sentence, then "Members by group (N)" behind a plain button (`KW.reveal`): one line per
workload, "deployment/api · pod/api-1, pod/api-2") and the
`summary.replicas` sentences (`js/incshape.js`). None of them shows
when the server sent none.

What's wrong?, Why? and What should I do? are always in the Summary tab.
What's wrong? shows `summary.what`; when that sentence only repeats the
title (the headline fallback of an issue kwatch knows little about),
it quotes what Kubernetes said last instead ("Kubernetes says:
FailedMount — …", the newest of `warnings`), and with no warning the
question is left out. The whole title under the heading shows only
when the heading cut it and it adds at least three words beyond the
heading and What's wrong?, so one sentence is never shown three times. What should I do? without fix steps (and
without a release to undo) says kwatch has none yet and gives three
read-only commands to start with: `kubectl describe` of the object,
`kubectl logs <kind>/<name> --all-containers --tail=50` for a kind with
pods, and the namespace's Warning events (`-A` without a namespace),
then a link to the Proof tab; the runbook link follows when there is
one. Why this mattered: before the tabs, an issue whose `what` only
repeated its title showed it as the description line and hid the
question, and an issue without steps hid What should I do?. Who was
alerted? (Alerts tab) always answers, with the acknowledge command
while the issue is open and not acknowledged, alerted or not.

**Tabs** (`KW.ISSUE_TABS`): **Summary** (the questions above, the
stepper and notes row; no count), **Timeline**
(what happened, step by step,
with the states strip, and what changed just before; a resolve marks
"done" in green, except "deleted while it was still failing", a
warning), **Proof**
(failing probe, why it's waiting to start, logs, containers, recent
warnings, node), **Impact** (who it hits, affected objects, traffic,
other issues), **Alerts** (Who was alerted?, alert status, who was
told and what we sent)
and **Details** (why kwatch thinks this, all steps to fix, same error
elsewhere, seen before, more details). A tab names its count only
when it is above 1 ("Proof 1" says nothing), and an
empty tab says so in one sentence. Keys: `s` `t` `p` `i` `a` `d` pick
a tab from anywhere on the page, `←` `→` (and Home, End) move between
tabs when one is focused (`tablist`/`tab`/`tabpanel` roles, each tab
`aria-controls` its panel). The open tab is in the address
(`/issues/<id>#evidence`, `#summary` …), replaced rather than pushed,
so a reload, Back to the issue or a pasted link opens that tab; without
one the page opens Summary (no longer the tab last picked in this
browser: the questions must come first). The old `?tab=evidence` link
opens Details. The tab bar is sticky at the top of the window; picking
another tab while it is stuck scrolls back to the start of the panels.
An update in place never redraws the tab bar, so the tab stays.

**The drawer** (see "The preview drawer"): a click on a row of the
Issues table opens the same card in a panel beside the table, with the
questions and Who was alerted? inside the card (the page moves them
into its tabs; the drawer has none), and "On the full page: Timeline
(1) · Impact (3) …" links instead of the tabs.

## Releases

There is no Releases page: a release is part of the issue it caused.
`/releases` redirects to `/issues`; `/api/releases` is gone (the
dashboard was only in release candidates). kwatch still watches every
rollout of a Deployment, StatefulSet or DaemonSet and keeps its book of
releases (`dashboard.releases` in the state file) as before; the book
drives the alerts, the undo commands and the two places below.

A release is a change of the pod template (an image, the environment,
resources, probes, config references, volumes, `kubectl rollout
restart`); a replica, pause or label change is none. kwatch's own
Deployment and namespaces it does not watch are left out.

**On the issue** (`js/release.js`, from `release` on
`/api/incidents/{id}`): a row of the summary between the proof and
"What to do", shown only when a release is linked to the issue. Its
label follows the verdict: "Likely caused by a release" for failed,
down and regressed; "A release near this issue" for the others (the
release is then only close in time). It shows the workload (mono), when
it rolled out and how long before or after the issue started, the
verdict as a chip with a sentence, what changed ("Image app: api:1.4 →
api:1.5", "Also changed: environment, probes", the GitOps application or
the field manager, the `kubernetes.io/change-cause` note) and how to
undo it. It adds the restarts per hour before and after and the first
fatal line a new container stopped with, only when kept. The undo:

- a workload Argo CD or Flux deploys: "Revert the change in Git: a
  rollback in the cluster would be overwritten by the next sync" (text
  only);
- a Helm release (the `meta.helm.sh/release-name` annotation):
  `helm rollback <release> -n <release namespace>`, the namespace from
  `meta.helm.sh/release-namespace`, else the workload's; a chart label
  alone (`helm template | kubectl apply`) is no release and takes the
  kubectl undo;
- anything else: `kubectl rollout undo <kind>/<name> -n <namespace>`.

**Source links** (`KW.sourceLinks` in `js/release.js`, from `links` on
the release, each change and a blamed change's proof;
`source_links.go`): one muted line "Source: Argo CD app shop · commit
1a2b3c4 · image api:1.5". The server builds the links only from what the
objects carry (the GitOps app, the `org.opencontainers.image.source` and
`.revision` annotations, the image) and `app.gitOpsLinks`; a link without
a URL, or with one that is not http(s), is text. Links open in a new tab
with `rel="noopener noreferrer"`.

A command comes with "Run this in your terminal. kwatch does not change
your cluster." and a Copy button: the dashboard stays read-only. Only
the workload's newest release offers a command: a rollback goes back one
revision from what runs now, so on an older release it would bring back
the newer one. An older release says to undo from the newest.

**On the Overview**: one line when there were releases in the last 24
hours: "4 releases in the last 24 hours, 1 went wrong" ("all fine so
far" when none did). "went wrong" links to the issue (one) or to
`/issues?status=all&release=bad` (several): the issues that releases
which went wrong caused. A release that went wrong without an issue (a
regression: the release watch saw the new version restart far more than
the previous one, but no issue opened) has no issue to link, so the line
lists up to five such releases beneath it with their verdict and time. No
issue is opened for it.

A Deployment stalls only when it misses its progress deadline: a slow
rollout that keeps going is still rolling out. A StatefulSet or
DaemonSet stalls when no replica was updated or got ready for 15
minutes; one that waits for people on purpose (the `OnDelete` strategy,
a StatefulSet partition) never stalls. Without change history
no release shows this detail, even one kept from an earlier run.

| Verdict | Means |
|:--|:--|
| Rolling out | the new pods are still replacing the old ones |
| Watching | rolled out; watched for 15 minutes, as the release watch compares a new revision with the previous one |
| Healthy | rolled out and nothing broke while kwatch watched it |
| Regressed | the release watch found the new version restarting far more than the previous one |
| Failed | an issue people were told of started about the workload while it was watched, or the rollout stalled, while the workload still has ready replicas |
| Down | as Failed, with no ready replica |
| Replaced | a newer release came before a verdict |
| Unknown | kwatch saw the release more than 30 minutes after it happened (after a restart, say) |

A release keeps the worst verdict it reached while watched (its rollout
time plus 15 minutes). A healthy release sends no message and nothing
is added to the digest. A release that went wrong is reported by the
issue it causes; when the release is at least the likely cause, its
message offers the same undo (a revert in Git for Argo CD and Flux, a
Helm rollback, or a rollback to the revision before the release). The
book is kept in the state file (`dashboard.releases`), at most 500
releases or 7 days, and in memory without one; it is looked at every 15
seconds.

## How it connects

The Impact tab of an issue (`js/map.js`, `js/maplayout.js`, `map.css`, from
`map` in `GET /api/incidents/{id}`) draws how the objects around the issue
connect, from relations every cluster has: an Ingress or HTTPRoute routes
to a Service, a Service sends to the workload whose pods it selects (pods
are folded into their Deployment, StatefulSet, DaemonSet or CronJob, "2/3
ready"), and, where kwatch knows them (configuration or observed calls),
the Services a workload calls, including those of other namespaces (dashed
boxes). The fold stays hidden when kwatch knows no connection. There is no
separate Map page and no `/map` or `/api/map`.

- Boxes take the color of the worst open issue touching them: urgent red,
  needs attention amber, low outlined, no open issue plain. A box with an
  issue opens it. Boxes are reachable with Tab and open with Enter.
- Objects are laid out left to right by how traffic flows, ordered in each
  column to keep crossings few, and drawn as SVG with no outside library.
- **As a list** shows the same objects and edges as text under the drawing;
  under 700 px wide only the list shows.

## Activity

`/activity` (`js/activity.js`, see "Activity API")
lists what changed recently, newest first, grouped under plain day
headings ("Today", "Yesterday", then "Mon 23 Nov", with the year only
when it is not this year; each an `h3` in an `li.act-day`, a band of
the surface colour with the rows' side padding, never on the card's
edge, drawn again
with the list so "Show more" never duplicates one; days follow the
Local/UTC switch, and "Yesterday" is the calendar day before today in
that zone, not 24 hours back, so a clock change does not move it). A
row shows its time ("14:02", "14:02 UTC" in UTC); a row of today adds
how long ago under it ("3 h ago", `.act-ago`, ticking), an older day's
heading says the day. The exact date and time with seconds is the
time's tooltip. One row per change with the
time, what happened (New, More urgent, Came back, Resolved), the
severity, "Settled before alerting" on a resolve that reached nobody,
the title (two lines at most) and where. "Last hour" / "Last 24 hours"
pick the window (`?since=24h`); one line counts the changes by kind
("6 changes in the last hour: 1 came back, 5 resolved."). With none it
says "Nothing changed in the last hour." in an empty box.

Changes nobody was told about are left out by default: an issue that
settled before alerting (kwatch confirmed it, then it recovered or moved
before a message went out), its resolve, and earlier occurrences no
message reached. A blip while a rollout settles or while kwatch itself
restarts is not news to the reader. "Show 12 changes nobody was told
about" adds them back, each marked "Settled before alerting", and keeps
the choice in the address (`?untold=1`); "Hide changes nobody was told
about" removes them again. The link shows only when there are some.

Where kwatch was not running (`notWatching` of `/api/activity`), a
marker row sits between the changes before and after the gap
(`KW.offMarker`, `.off-mark`): "NOT WATCHING kwatch was not running
from 02:10 to 08:40 (6 h 30 min), so nothing in that time was seen."
A gap older than the last change listed is shown only when the list
reaches the window's start; the count line adds "kwatch was not running
for part of this time; it is marked below." An issue's timeline does
the same from the issue's `notWatching` (the spans while it was open),
and its memory and CPU chart hatches each hour off for 10 min or more
and says how many in its summary.

## kwatch page

`/kwatch` (`js/kwatchpage.js`, `ovcoverage.js`, from `/api/kwatch`,
`/api/status` and `/api/coverage`) answers "is kwatch itself working,
can it see the cluster, and do alerts get out". **About this kwatch**
(version, plan, last check, scope) comes first, a slim card across the
top; then the same notices as the
Overview plus "kwatch can't read pod logs", one verdict line ("kwatch is
running, but some alerts aren't getting out"; under it the outlined
badge "Non-production cluster: nothing pages" while the `kwatch` part
of `/api/status` has `nonProduction`, nothing otherwise), and the cards **kwatch
itself** (running since, last restart and why, last API contact,
messages waiting, restarts in the last 24 hours on a time line, and under
it "Not watching for about 5 min in the last 24 hours." from the
`notWatchingSeconds` of the `kwatch` part: the time between each recorded
stop (`self.restarts[].stoppedAt`) and the next start, cut to the day;
restarts with no stop time, such as a crash, are not guessed and the page
says how many it left out, `gapUnknown`; the green verdict repeats it
when it is 15 min or more), the **Standby** row (`kwatch.standbys`: how many
standbys have everything on disk and could take over now, amber when
none; absent when the chart runs none), the **Heartbeat** row (`kwatch.heartbeat`,
words in `KW.TERMS.heartbeat`: pinging with the interval and last ping,
failing with why and since when (amber), waiting, not set up with the
setting to use;
never a warning when not set up) beside
**Resources**, then **Where alerts
go** (`delivery`, per channel: kind, the last failure or "delivering", a
bar of sent, failed and retrying with the numbers in words, the last
error; the counts are the alerts about issues from the send trail,
the same sends Activity's alerted issues come from, while "last sent"
also counts summaries and digests, so a quiet day says "No alerts
about issues in the last 24 hours."; without the trail, `noCounts`,
the counts are said to be unavailable, never zero); **Resources** is (`resources`: a gauge each for memory "44% of
what it can use: 150 MB of 461 MB", CPU "0.04 of 0.5 cores (8%)" and
disk "96 MB of 1 GB volume (9%)" with the state file under it, "State
file 38 MB (cap 512 MB)"; CPU and disk amber from 70%, red from 90%;
without a limit the use and "no limit set", no gauge; a part kwatch
can't read is left out). Memory is the Go memory (`goUsed`) against
the Go memory limit (`goLimit`, else the container `limit`), with
"The container shows 389 MB of its 512 MB limit; includes 154 MB of
state-file cache the system can free." under it: the container's
figure counts pages of the mapped state file the kernel takes back, so
it is information, never the warning. The gauge, the chip and the
headline ("kwatch is using most of its memory", "kwatch is almost out
of memory") follow the server's `level` only,
then across the page **What kwatch is watching** (`coverage`: "233 of
236 kinds of objects watched" with a bar and counts that can't be read,
not read yet and not watched, then, always shown (no fold), the
namespaces, the kinds, the gaps and the "Permission to add" YAML, see
"Watch coverage"; `/kwatch#cov` scrolls to them). Half-width cards come in pairs, so
no row has a gap: one left without its pair takes the whole row. Before
`resources` is known the Resources card is the old **State file** gauge.
Last, only when there are some, **Likely wrong causes (last 7 days)**
(`likelyMisses`): issues that recovered after something other than
the cause they named changed, each linking to its issue with the cause it
named and what changed instead, and, while the flight recording still
holds it (48 hours), the `kubectl exec … kwatch replay-export --since …
--until …` command to export it (see "Cause self-check" in
docs/production-operations.md).

Spot node: `kwatch.spotNode` (`kwatch_gaps.go`) is `{label}` when kwatch's
own node (`Options.NodeName`, from `NODE_NAME`) carries one of the known spot
labels in the model; the page (`spotNotice`, words in `KW.TERMS.spot`) shows a
plain notice with optional next steps (priority class, nodeSelector or
affinity) and no provider advice. No matching label, no notice.

Blind spots: `kwatch.blindSpots` of `/api/status` (`blind_spots.go`,
from `health.ComponentErrors`, wired in `app/dashboard_blind_spots.go`)
lists each optional part that does not work as `{part, reason}`;
`pod-logs` and `coverage` are left out, the page shows them from their
own fields. `KW.blindWords` (pages.js) words them from
`KW.TERMS.blind` (head: what kwatch can't do; text: why and what it
means, never a fix step). Each gets an amber notice above the verdict;
`KW.selfIssues` adds its head, so the side bar's dot counts it
(`data-count`, "N things need a look") and the verdict says "kwatch is
running, but N things need a look" without repeating the notices.
`KW.blindList` adds one more entry, `scope-waiting`, when
`kwatch.scopeWaiting` (`incident.Manager.ScopeWaiting`, read through the
incident source in `incident_waits.go`) counts announcements waiting
only for a namespace's labels: "N issues are waiting: kwatch hasn't
read their namespace's labels yet", counted like the others; absent at 0.

A kwatch still reading the cluster says so once: the verdict tile
("kwatch is starting up", on the Overview "kwatch is loading what it
knows") carries the progress meter (`KW.startupLine`); no notice beside
it. About says "Watching" once ("every namespace").

Cluster name: `cluster` of `/api/status` (the status report's, the name
alerts carry). `KW.cluster` = `{name, label, nonProduction}` (label
"unnamed cluster" when unset), set by `KW.selfDot` on every status
read, null before sign-in and on the sign-in page. The kwatch health
page adds `kwatch.clusterName` of `/api/status` ({name, source, notice}):
"Cluster name: x (configured | from the node label ...)" or, without a
name, the Setup checklist's "Cluster name" item ("!": "This cluster has
no name. Set app.clusterName in the chart's values, …"), the one place
it is said; the server's `notice` is no longer drawn as a second notice. The side bar shows it
under the brand with the outlined "Non-production" chip; the tab title
reads "Issues - shop-eu (non-production) - kwatch" (`KW.clusterTitle`).
Copy summary reads `KW.cluster`. Not shown before sign-in: the name may
say more than the address does.

## Keyboard

The **?** beside the logo opens the help: the colors and alert levels,
the states in `KW.STATE`'s words, "Settled before alerting", and the
keys. It opens above the page and scrolls inside when the window is
short.

| Keys | Does |
|:--|:--|
| `g` then `o` / `i` / `a` / `k` | Overview / Issues / Activity / kwatch |
| `/` | search the issues |
| `j` `k` | next / previous row, or issue while one is open beside the table |
| `Enter` | open the issue beside the table (Cmd or Ctrl and click: its own page in a new tab) |
| `s` `t` `p` `i` `a` `d` | on an issue page: Summary / Timeline / Proof / Impact / Alerts / Details |
| `←` `→` | move between the issue page's tabs |
| `[` `]` | previous / next issue in your list, on an issue page or beside the table |
| `?`, `Esc` | show or hide the help; `Esc` also closes the issue beside the table |

## Issue summary

`/api/incidents/{id}` carries `summary`, the top of the issue page in
five lines, computed by the server from the other parts of the same
response (before they are cut to the size limit), so the page never
stitches it from twenty fields. Every text is redacted.

**The page never says less than the alert.** `summary.said` is the latest
announcement line by line (`pipeline.Said` over the composed message), with
the time it was written. "Why?" shows those lines, "What should I do?" starts
with its fix and commands; the built-in cause sentence is the fallback for an
incident without one. Do not reword them in the page. Its redaction is the
message's (credentials removed, private addresses kept). Counts in it are as
of its time, so live counts say "now" and what they count ("6 restarts now").
"What's wrong?" starts with what is broken; who is affected follows, and a
line that only says kwatch sees no route or Service is not sent.
`scenarios.TestScenarioIssuePageCarriesTheMessage` holds the page to this
over every scenario.

| Field | Data |
|:--|:--|
| `what` | one plain sentence of what is wrong, the visible symptom first: a Service of the issue with endpoints and none ready ("Deployment api in shop is not serving traffic: Service api has 0 of 3 endpoints ready."), else a failing probe, readiness first ("… is failing its readiness check, so it gets no traffic."; a liveness probe only when the kubelet killed the container for it, not after the container crashed by itself), else the failure family ("keeps crashing (12 restarts)", "is stuck pending: no node can run it (3 pods waiting)", "can't pull its image" …), else the headline. A resolved issue is in the past tense ("was stuck pending."). At most 500 characters |
| `why` | `text`, the cause sentence (empty without a cause), `confidence` (`high` at a score of 0.70 or more with no rival cause, `likely` from 0.50, else `possible`; empty without a cause) and `causeKnown` |
| `proof` | up to 3 pieces of evidence, at most one per `kind`, in this order of strength: `probe` (the most often failing probe with the kubelet's message), `log` (the last captured log line that reports an error, panic, failure, refusal or timeout, or that says the application is unhealthy, not ready or answered a 5xx status; this includes the line a running container logged while its probe got an HTTP error status, which investigation captures), `exit` (how the most restarted container last ended: reason and exit code, from the live containers or else the latest break), `scheduler` (why pods wait for a node), `endpoints` (the Service or Ingress that lost the most ready endpoints), `change` (the change the likely cause blames), `node` (a node not ready or with an unhealthy condition) and `event` (the Warning event repeated most). Each item is `{kind, text, detail, count, at}`: `text` short and plain, `detail` the raw value (the log line, the probe message), at most 300 characters. An item whose raw value (case and spacing aside) an earlier one already showed is skipped for the next of its kind: a probe message repeated as a Warning event is shown once. A container that exited by itself with an error code ranks `log` and `exit` above a liveness probe (readiness keeps its place): the probe failing while it restarts is a symptom. When the kubelet killed it for the probe (a Warning event "failed liveness probe, will be restarted"), the liveness probe leads and an exit 137 or 143 reads "restarted by kubelet after failing its liveness check", unless a captured log line shows the program had already stopped with a fatal error at start (an unhandled exception, a panic, an invalid or missing setting: `explain.FatalStartLine`): that line then leads, before the probe |
| `next` | the first fix step, `{text, command, more}`, `more` counting the steps after it; absent without steps |
| `told` | per channel the incident's messages reached, `{name, provider, kind, state, at}`: `kind` is `pager` (the send trail marks it, or a pager row exists), `chat`, `email` or `other`; `state` is the pager's own alert state for a pager (`open`, `closed`, `failed`, `pending`), else the latest send's (`sent`, `failed`, `pending` while it is retried); pagers first, then by name |
| `stage` | for a stepper: `step` is `confirming` (settling), `happening` (open or flapping), `recovering` or `resolved`, `since` the latest transition into that state (else the opened, recovering-since or resolved time), `flapping` and `stoppedTracking` |
| `users` | whether users reach what fails (`incident.UsersOf`, from the routes, Services and EndpointSlices the model holds now): `{text, state, route, service, ready, total, callers}`. `state` is `affected` (a route leads to a Service with no ready endpoint: "Users are affected: route shop.example.com → api has 0 of 3 ready endpoints."), `served` ("Users are still served: …"), `unknown` (the route's Service or its endpoints are not seen), `no-route` (Services but no route kwatch sees, with their endpoints and the other workloads whose pods call them: "Service api has 2 of 3 ready endpoints; kwatch does not see a route to it from outside the cluster; other workloads that call it: orders, service-c.") or `no-service` ("kwatch does not see a Service or a route in front of it."). It never says "internal". Absent on a resolved issue. It changes no alert level |
| `grouped` | why an issue that holds two or more workloads or objects besides its root is one issue (`incident.GroupingOf`): `{text, basis, groups, more}`. `text` is one sentence ("Grouped because all 12 pods run on node n1, which is not ready.", "Grouped because 7 workloads log the same error: …", "Grouped because both workloads were changed to image service-b:1.5."); `basis` is `node`, `place`, `namespace`, `error`, `image`, `release`, `dependency`, `chain`, `cause` or `leftover`; `groups` the members by the workload or object they belong to, largest first, 10 groups of 5 members at most (`more` counts the rest). Absent for a single-object issue and when nothing names what they share |
| `replicas` | when only some pods of one workload fail: what every failing pod shares and no healthy (ready) pod has, at most two sentences, strongest first (digest of one tag, ReplicaSet or revision, node architecture, instance type, zone, node, QoS class): "Only the 3 pods on arm64 nodes fail; the 4 pods on amd64 nodes are healthy." Needs 2 failing and 1 healthy pod and a clean split (`explain.ReplicaSplit`, the counterfactual difference check's traits); a mixed split says nothing. An observation: the cause, when one is proven, still leads in `why`. Absent on a resolved issue |

The summary is cut last when the detail is over the size limit: first
channels down to 3, its texts to 100 characters, proof down to 1, then
`told`, `next` and `proof` go (`truncated.summaryTold`,
`summaryNext`, `summaryProof`) and the texts are cut to 40. The step's
command is never cut.

## Issue page context

`/api/incidents/{id}` carries these parts besides the incident itself.
Each is omitted when there is nothing to show, bounded where it is built,
cut further by the response size limit (64 KiB) in a fixed order, and
counted in `truncated` when entries are left out. `truncated` has one
count for every list above (`transitions`, `snapshots`, `snapshotRows`,
`phases`, `fixSteps`, `causedBy`, `causing`, `pager`, `sent`,
`movedFrom`, `changedBeforeRecovery`, `changes`, `containers` ...) and
`texts`, how many long texts were shortened (titles, cause, fix steps,
reasons, sent texts, change values ...). When `texts` is more than 0 the
notes row of the summary card says "Some text shortened".

| Field | Section | Source | Bound |
|:--|:--|:--|:--|
| `changes`, `fixedBy`, `fix` | What changed just before | the changes the incident stored while it was live (first), merged with the inventory's change history around the root (what it uses, routes to or scales it, its node), from 30 minutes before the failure began (`onset`, sent beside them:
the earliest start of the current failing members, which can be hours
after `firstSeen`) until it resolved; `fixedBy` is the change kwatch judged fixed it, and a change with `cause` is the one the likely cause blames (the page marks it "Likely cause" and names it in the summary card). Each change carries `fields` (`path`, `before`, `after`) for a diff: at most 6, values redacted and cut to 160 bytes, and the data of a Secret or ConfigMap names its key only (`after` is `added`, `changed` or `removed`) | 8, before first, then during |
| `seenBefore` | Seen before | the incident's own history of earlier occurrences of the same root (kwatch keeps the last 30) | 30 |
| `snapshot`, `snapshots` | When it broke | the failing containers (not ready, restarted, or waiting or ended for a reason) of the incident's pods, stored when it opened (`reason: "first break"`) and replaced each time it got worse (`"got worse"`: its tier rose or it reopened); same row fields as `containers`, as they were then. `snapshot` is the latest of `snapshots` (oldest first) | 2 snapshots, 10 containers each |
| `transitions` | the states strip | every state and tier change: `at`, `kind` (`opened`, `announced`, `recovering`, `failing again`, `flapping`, `reopened`, `resolved`, `state changed`, `tier raised`, `tier lowered`), `from`, `to` (state names, or tier names for a tier change) | 50 newest |
| `why` | Why this level, why still open | `alertLevelReason`: why the incident is at its alert level, in plain words (a page rule, a known or routine failure, a configured override, a level kept from earlier …); `stillOpenReason`, e.g. "Looks better; closes after 3m healthy, 1m20s so far", "Confirming: making sure it still fails before alerting, 40s left", "Flapping: waiting for 30m stable, 5m so far"; `holdTotal` and `holdElapsed` in seconds; `cannotSee`, true when kwatch can't see the object right now (the page says so and shows no countdown); `pagingHeldReason`, "Paging held: cluster is scaling" on a page that waits for the cluster's scaling to settle (absent otherwise), with `pagingHeldUntil`, when the hold ends if no node changes again; `unverifiedReason`, "kwatch can't verify this right now: …" when a finding has been held 10 minutes over a kind kwatch can no longer read (absent otherwise). An incident the non-production setting kept from paging has an `alertLevelReason` that starts "Not paged: non-production cluster". Timers come from kwatch's latest tick; a resolved incident has only `alertLevelReason` | |
| `ack` | Acknowledged | `note` (the annotation's text, redacted), `since` (when kwatch saw it or its note change), `by` (the tool that wrote it: the field manager the object's managed fields name for the `kwatch.dev/ack` key, such as `kubectl-annotate`; absent when they name none) and `on` (the object that carries it) | |
| `causedBy`, `causing` | Caused by, Other issues | the other open incidents this one is caused by and the ones it causes, as the reasoning ties them (a failure chain that goes on past its limit into the other's failures, or a cause rooted at the other's root): `id`, `title` (the headline of its last message, else its root), `severity`, `state` | 5 each |
| `blastRadius` | Who it hits | one line from the impact and the failing pods, such as "Affects 2 services, 1 ingress and 3 of 4 pods of service-b"; once nothing fails (or after the resolve), the widest it reached | |
| `phases` | the states strip | that history and the incident's open, recovering and resolve times | the last 24 hours |
| `containers` | Containers | the live inventory: the containers of the root's and failing objects' pods, with requests, limits and kubelet usage | 10, most restarted first |
| `affected` | Affected objects | root (`root`, shown as "this issue's object"), the object the likely cause blames when it is not the root (the object of its blamed change, `status: cause`, shown as "Likely cause"), merged roots, failing objects (a container counts as its pod) and impact, with `kubectl` commands | 20 |
| `deliveries` | Who was told | delivery's send trail per incident, saved in the state file (provider, kind, placement, result, retries, scrubbed error, `reason`, the failure in plain words such as "token refused (401)" or "rejected: message too long", and `fallbackFor`, the provider a fallback stood in for; both named as products are, "PagerDuty"); rows read "Slack · update sent" | 16: the newest and the first accepted |
| `warnings` | Recent warnings | Kubernetes Warning events (inventory notes) on the root, merged roots, failing objects, impact, pods and their containers, from 30 minutes before it opened; folded by reason and redacted message, with count, last seen and the object | 10 newest |
| `traffic` | Traffic impact | the Services among the incident's objects or selecting / routed to its pods, and the Ingresses routing to them: ready vs total endpoints summed over their EndpointSlices now; a Service is left out when no EndpointSlice is known in its namespace | 8, not-ready first |
| `nodes` | Node | the root node, or the nodes the incident's pods run on: zone, pool, instance type, spot / on-demand (`karpenter.sh/capacity-type`, `eks.amazonaws.com/capacityType`, `cloud.google.com/gke-spot`, `cloud.google.com/gke-preemptible`, `kubernetes.azure.com/scalesetpriority`), age, unhealthy conditions (redacted), the incident's pods on it and other pods on it not ready | 3 nodes, 6 conditions, 256 pods read per node |
| `probes` | Failing probe | the containers of liveness / readiness / startup probe findings: check (`http /path :port`, `tcp :port`, `grpc :port`, `exec <program>`; exec arguments are never recorded), delay, timeout, period, failure threshold, and the latest `Unhealthy` event (redacted) | 4 |
| `timing` | "Alert status" | `startedAt` (the earliest start of its failure findings, as Kubernetes reported it, never after it opened), `noticedAt` (when kwatch opened it), `toldAt` and `toldVia` (the first message a channel accepted since the issue first opened, a reopen included: shown as "First alert" and "alerted"), `lastToldAt` and `lastToldVia` (the latest one: shown as "Last update"), all from the delivery trail | |
| `sameTime` | Other issues ("Started at the same time") | the other incidents that opened within 5 minutes of this one (`id`, `title`, `severity`, `state`, `namespace`, `startedAt`, `relation`): `same node` (a node they share that was failing when they started, from what the inventory keeps rather than its state now: removed then, before, or within 30 minutes after the later start, or gone with no record of when; a failing health mark then; its Ready flips putting it not Ready then; or a memory, disk, PID or network pressure condition set by then. A node that has since recovered still counts, a healthy shared node never does; a root, merged root, or the node their pods run on or, once deleted, ran on; checked for the 64 nearest), then `same namespace`, then `cluster`, nearest start first; active quiet issues are left out | 8 |
| `usageHours` | Containers ("Memory, last 24 hours", or CPU) | only as evidence: memory when a finding is about memory (OOMKilled, memory high) or a container was killed for it or uses 90 % or more of its limit; CPU only for a CPU throttling finding. Per container: `metric` (`memory` in bytes, `cpu` in millicores), `limit`, and `peaks` (`start`, `value`), the kubelet stats poller's hourly peaks, oldest first | 3 histories, 24 peaks each |
| `pager` | Alert status | one row per pager that holds this incident: `provider`, `name`, `state` (`open`: paged and not resolved there, `closed`, `failed`: refused for good, `pending`: still retried), `pagedAt`, `closedAt` and the last failure's plain `reason`; drawn as lines such as "Paged PagerDuty at 12:31 · still open on the pager" | |
| `sent` | What we sent | the latest message each channel accepted: `provider`, `name`, `at`, `kind` and `text`, the plain text kwatch composed before the channel's own formatting, at most 2 KiB (`cut` says it was shortened); sorted by provider | |
| `moved` | "Moved into", "Includes earlier issues" | `into`, the issue this one was moved into, and `from`, the earlier issues moved into it (each `id` and `title`); only issues kwatch still keeps | |
| `logsNotReadable` | "Crash output not shown" | true when the log section is empty because kwatch may not read pod logs | |
| `changedBeforeRecovery` | Changed just before it recovered | on a resolved issue only: the changes made shortly before it stopped failing, newest first, same shape as `changes`. It never says they were the fix | 2 |
| `title`, `untold` | the issue's title and its "Settled before alerting" mark | `title` (also on list items) is the incident's problem title: the lead of its announcement, written when it opens and when the problem changes, never an update's, a recovery's or a move's wording, at most 140 characters; the root's key only when there is none. `untold` (also on list items, and part of the row's `rev`) marks an issue no message reached: it settled, recovered or moved before alerting | |
| `stoppedTracking`, `stillCrashing` | the "Stopped watching" banner | `stoppedTracking` (also on list items, and part of the row's `rev`) is set on a resolved issue that kwatch stopped following while it was still failing; `stillCrashing` says a container still crashed (else it was short of replicas) | |
| `waiting` | Why it's waiting to start | the incident's pods that are Pending with `PodScheduled=False`: the newest `FailedScheduling` event, else the condition message (redacted), parsed into plain-words reasons with node counts, plus the raw message | 1 message, 8 reasons |

Fields another part of kwatch may add are drawn when present and
ignored when absent: `causedBy` (one issue or a list, each an `id` and
`title`) as "Caused by: …" first in the notes row of the summary card,
`causing` as "Also causing" in Impact's "Other issues", and
`blastRadius` (a sentence, or counts) as "Who it hits" in Impact.

**Alert status** (`js/incwhy.js`) is the first section of the Alerts
tab; why it is still open also shows under the stepper. It says why it is still open in plain words ("Looks better ·
closes after 3 min healthy · 1 min 20 s so far") with a bar that fills
each second between reads while `holdTotal` and `holdElapsed` run (a
settling issue counts its "40 s left" down); "Why you got this alert:"
with `alertLevelReason`; "Started 12:30 · kwatch noticed 12:30 ·
told Slack 12:31" from `timing` (each with a tooltip that has the
seconds); one line for each pager in `pager` ("Paged PagerDuty at 12:31 ·
still open on the pager", or "page failed: token refused (401)"); and the
acknowledgement, "Acknowledged 12:40 by kubectl-annotate · “note”", or,
when nobody has, the command that sets it
(`kubectl -n <ns> annotate <kind>/<name> kwatch.dev/ack="looking into
it"`) and the one that removes it (`kwatch.dev/ack-`): the dashboard
only reads. The timers are left out of the comparison that decides
whether the issue changed, so a ticking timer never shows "This issue
changed"; a new read moves only the timer.

When `why.cannotSee` is set, the notes row says "Can't see it right
now" (the tooltip: "kwatch can't see this right now, so it stays open
until it can check again.") and no countdown runs; an acknowledgement
is also a note there, "Acknowledged 12:40 by kubectl-annotate", with the
note in its tooltip.

The states strip (`js/transitions.js`, in the Timeline tab) is drawn from `transitions` when
there are any (one segment per state, so every flap shows; alert level
changes are marks above it), else from `phases`. Transitions are also
entries of "What happened, step by step", except the opening and those a
timeline note already tells within a minute. "Containers" offers "At
first break (12:30)", "When it got worse (12:41)" and "Now" when
`snapshots` exist. Each change with `fields` has "Show what changed": the
path, before → after, or for Secret and ConfigMap data only that the key
was added, changed or removed.

**Changed since you last looked** (`js/lastlook.js`, `localStorage`
key `kwatch.looked`, this browser only, at most 200 issues, forgotten
after 8 days): the browser keeps when it last showed each issue. On the
next visit the notes row says "3 things changed since you last
looked (12:05)" and the newer timeline entries, transitions, changes and
warnings carry a "New" mark. The first visit marks nothing; without
`localStorage` nothing is marked.

The header's **Copy summary** button copies, built in the browser
from this response: the title, severity in plain words, state when not
"happening now", where, since (UTC), likely cause, the first fix step and
its command, and a link to the page.

Small things on the issue page. A secret kwatch hid (`[redacted]`) in a
log line, a timeline entry or a sent text shows as a small "hidden" tag.
When `logsNotReadable` is set, the Logs section says "Crash output not
shown: kwatch isn't allowed to read pod logs." with a link to the
coverage panel that says how to allow it. A resolved issue that kwatch
gave up on shows a "Stopped watching" banner that says it is not fixed
and whether a container still crashed or it was short of replicas. "What
we sent" lists, folded, the text each channel accepted, with its time
and "(shortened)" when it was cut.

`changes` needs the change
analysis (`analysis.changes`), and usage readings exist only where the
kubelet stats poller runs (`core.nodes.usage`); without them those parts
are simply absent. Containers and usage are the inventory as it is now,
not as it was when the issue started (the `snapshot` keeps them as they
were when it broke); the change history reaches back about two hours,
while the changes an incident stored (at most 12, looked for once a
minute while it is live) are kept with it in the state file, as are its
snapshots, transitions and acknowledgement. The send trail survives a
restart too (it is kept in the state file for the 512 most recent
incidents). An incident saved by an older kwatch has none of these until
they happen again.
Usage changes on every read, so a new reading redraws only the Containers
section, not the open sections around it.

`capturedLogLines` are the output lines and quoted facts the incident's
messages carried, at most 25, kept with the incident (and in the state
file). When more arrive than fit, kwatch keeps the start of the trouble
and the most recent lines rather than only the newest: the first line
that names a failure and is not a stack frame (the same rule that picks
the error line a message quotes) and up to 8 lines from it, then a line
`… N lines skipped …` counting what was left out, then the newest lines.
Lines from before that first error are dropped. Later lines move past
the marker and its count grows, so the start stays however long the
incident runs. Without any error line the newest 25 are kept.

The container usage history behind the Containers section (the 24-hour
memory and CPU peaks, and the run before the last restart) is saved in
the state file and survives a restart of kwatch; see "Kubelet stats" in
`production-operations.md`.

**What changed just before** (`context.js`) measures every change from
the detail's `onset` (else `firstSeen`), the time the server sorted it
into Before and During against, so the label, "10 min before it
started failing" and the caption "from 30 minutes before it started
failing (14:02)" always agree, even on an issue that first opened
hours earlier. The caption says "Changes made to this object and what
it uses (by people or automatically)", and an actor that is a
controller rather than a person or the deploy tool acting for one
(`system:*`, `kube-*`, `kubelet`, autoscalers and operators such as
karpenter or keda; `KW.automaticActor`) reads "by karpenter
(automatic)" (`TestBrowserChangesMeasureFromTheOnset`).
Under each change's line a muted sentence (`.cx-why`) says why it is
listed, in the server's words (`why`, `detail_change_reasons.go`):
"This is one of the failing pods", "This is the workload's own
template" (a rollout or image edit of the failing pods' workload),
"The failing pods mount this ConfigMap", "The failing pods use this
ServiceAccount", "This is the node the failing pods run on", "This
Service routes to the failing pods", "This NetworkPolicy selects the
failing pods", "This autoscaler scales the failing workload", "This
Ingress sends traffic to the failing pods through Service api", "This
is the object the likely cause names". Each comes from a link the
model holds (owned-by, mounts, references, runs-on, selects, scales,
routes-to) between the changed object and the failing members' pods
(at most 16) and workloads; a change with no such link (a neighbour
in the namespace) has no sentence (`TestChangeWhyNamesTheLinkToTheFailingPods`,
`TestBrowserChangesSayWhyEachIsShown`).

**Browser alerts by default** (`notify.js`, `notifyask.js`). Until
the reader chooses (nothing kept under `kwatch.notify`), alerts are
wanted at "Urgent and needs attention". A browser whose permission is
already granted subscribes at once; one that has not answered shows a
slim bar at the top of the content (`[data-ntf-ask]`, in the page
flow, so it never covers a row; one line on a desktop, wrapping on a
phone; `TestBrowserAlertsPromptDoesNotCoverRows`): "Turn on
alerts for Urgent and Needs attention issues", **Turn on alerts**
(asks the browser; a refusal is said in the card) and **No thanks**
(kept as off, so it never shows again). A browser that can't show
them, or has blocked them, gets no card. Any off the reader chooses is
kept. Pushed alerts keep `requireInteraction`.

**Browser alerts' check** (`notify.js`) reads the two lists of 100
issues only while browser alerts are on: off, it reads nothing and
forgets its last picture, so turning them on never tells what changed
meanwhile (the first read only takes the picture). On, a hidden tab
keeps its 30 s interval; a tab in view with the live stream up leaves
the reads to the stream's changes (at most every 10 s), so the two
never read the same lists twice (`TestBrowserNotifyReadsOnlyWhenAlertsAreOn`).
The "(n)" unseen count in a hidden tab's title comes from that check,
so it shows only with browser alerts on.

## Issues table

`/issues` (`js/issues.js`, with `issuetable.js`, `colmenu.js`,
`columns.js`, `issuesfilters.js`, `filterchips.js`, `dropdown.js`,
`selectmenu.js`, `issueslive.js`, `quickviews.js`, `viewopts.js` and
`prefs.js`, `pager.js`, `drawer.js`, `place.js`, `highlight.js`) is one
table for every issue, one row per
issue. The server filters, sorts and pages it, so it behaves the same
with ten issues or ten thousand.

**Status.** A switch at the top: *Active* (the default), *Resolved* or
*All*, each with its count; a line under it says what each means (no
tooltip). Next to it, **Filters** opens the other pickers (kind, state,
acknowledged, stopped watching, start time, resolved within); the
namespace picker and the search stay in view. Resolved and All show "Resolved within"
(last 24 hours, 3 days, or 7 days: kwatch keeps resolved issues a
week); it narrows resolved issues only, never active ones.

**Rows: what, why, how bad, how long.** Each row is the title (what is
wrong) and under it one muted line of why: the list item's `why`, the
issue page's Why? answer (`summary.why.text`) cut to one line
(`maxListWhy`, 140 characters, `listwhy.go`); without one, the part
of the title the short title leaves out (`KW.causeGist`). Never the
internal `rootCause` text ("service x explains 4 failures"): a row
says nothing rather than that. The server works the why out only for
the rows of the page it sends, from the incident alone (the same
`whyText` the page uses, without the inventory), and keeps it by a
fingerprint of everything that reads (`whyKey`: the row's rev, the
whole title, the captured log lines, the cause's root, mode and change,
each member's finding and owner), so a cached why is never stale. It
has one source: opening the issue page (whose why may say more, from
the inventory) never replaces it, so no row rev or list ETag changes
because someone read an issue. See `BenchmarkListPageWithWhy` for the
cost of a page of 100 rows over 2,000 issues with and without it.
The severity is said once: the row's colour bar and, first in the
marks line under the title, the level in words ("Urgent", in the
level's colour; greyed with the settled tooltip once it settled
before alerting; "Needs attention · not told yet" while kwatch is
still confirming it). Under a level heading (the Active list in its
default order, `.it-grouped`) the plain word is visually hidden, the
heading and the bar showing the level, and screen readers still hear
it; a settled or not-told-yet level says more than the heading and
stays. Sorted, or on Resolved and All, the word shows. On a phone the
card's last line puts a dot between its worded parts ("shop · for 60
days", "shop · Urgent · for 60 days" when sorted). There is no Severity column (a saved view or
column set that has `sev` drops it). Where says the namespace, and
the object only when the title does not name it already ("Deployment
api" needs no "deployment/api"; "Leftovers of …" does); the whole
place is in the cell's tooltip and on the issue page.

**Level headings.** In the default order of the Active list ("Most
urgent, then newest", `sort` empty) the rows sit under plain headings
"Urgent (3)", "Needs attention (9)", "Low (26)" (and "Quiet" when
shown: a `severity=silent` filter shows quiet rows), not tabs or
folds. Each level is its own `<tbody class="it-gbody">` whose first
row is the heading (`tr.it-group`, a `th` with `scope="rowgroup"`);
rows keep the server's order. A level the page does not know (a newer
server's) is headed "Other", never put under another level. The
counts are the list's (`facets.severity`), or the rows shown when a
search keeps only some of them. A live refresh that changes a row's
level in place moves that row under its level's heading (after that
level's last row), moves one from the old count to the new, and keeps
its focus; no other row moves. Any other order, and the Resolved and
All lists, are flat (one `<tbody>`). Headings carry no `data-id`, so
`j`/`k`, selection, the drawer, the live patch and the kept place see
rows only; clicks are handled on the table, across its bodies.

**Columns.** By default: the issue's title first and flexible (cut with
"…"; the tooltip has the whole title and the why;
after it, small marks for how often it failed again, `× 3`, New /
Changed since your last visit, the muted labels "Settled before
alerting" (see "Layout and reading order") and "Stopped watching", and
"12 objects" on an issue that groups the objects a removed or stopped
controller left behind, from the row's `leftoverObjects`),
where (one mono
cell: the namespace, or "whole cluster", then the object: `service-b ·
deployment/service-b-api`; it replaces the old Namespace and Object
columns, and a view that kept them keeps Where), status, when (on Active
"Going on": "for 3 h", or "now" under a minute, the exact start in
the tooltip; on Resolved "Resolved": "3 h ago"; "Going on or
resolved" on All). Acknowledged, start time and duration can be added in
the Columns panel. The Resolved list has no Status column
(every row is resolved). Status is in plain words:

| API state | Shown as | Tooltip |
|:--|:--|:--|
| `open` | Happening now | This is failing right now. |
| `settling` | Confirming | kwatch is checking before it alerts. |
| `flapping` | Keeps coming back | It keeps failing and recovering. |
| `recovering` | Looks better | It stopped failing; kwatch waits a little to be sure. |
| `resolved` | Resolved | It stopped failing and stayed fixed. |

A click anywhere on a row, or Enter on its title, opens the issue in a
drawer on the right, over the table (see "The preview drawer"); a row
never expands or collapses. The title is a real link to `/issues/<id>`,
and Cmd- or Ctrl-click, Shift-click or a middle click anywhere on the
row opens the issue page in a new tab. A click that ends a text
selection opens nothing. `j` / `k` move between rows; the row with the
keyboard focus is marked as a whole, and the focus stays on the same
row, heading, pager button or filter chip (by its key) when a live
update, a new page, a sort or a removed chip draws them again (a
removed chip hands it to its neighbour). A "Skip to issues" link,
first on the page for the keyboard, goes to the first row. Below 1100
px wide the Where column hides and the sidebar and page margins
narrow; below 900 px each row becomes a card
(the column name above each value, empty values left out), so the page
never scrolls sideways (a card: the title, where in two lines at most,
then the level, the time and the title's marks on one line where they
fit, wrapping only when they don't; the title cell and its marks are
`display: contents` there, so a card stays under 175 px with every
mark); the order is then picked with the "Sort"
picker above the table, since the column headers are hidden. The
title column keeps at least 14rem; the other columns have fixed widths
(so they stay put between views) unless dragged.

**Sorting.** A click on a column heading sorts by it on the server; a
second click reverses it. Each heading's menu (see "Columns you choose")
also has the two directions in the column's own words: "A→Z" and
"Z→A" for text, "Oldest first" and "Newest first" for times, "Least
urgent first" and "Most urgent first" for severity, "Shortest first"
and "Longest first" for duration. The heading carries `aria-sort` and
an arrow. Severity, the times, duration and repeats start high to low;
text starts A to Z. Without a sort the order is kwatch's, "Most
urgent, then newest": on Active, by severity (Urgent, Needs
attention, Low, Quiet), then the newest started; otherwise the latest
activity first. Within one severity, newest first holds whichever way
severity is sorted. Ties always fall back to the issue ID, so a page
never changes order on its own.

**Paging.** "Showing 51–100 of 4,812" under the table, with First,
Previous, the page numbers (`1 … 4 5 6 … 97`), Next, Last and the rows
per page (25, 50 or 100). The page is in the address (`page=3`) and
goes back to 1 when a filter, the order or the page size changes. A
page is always full: a list item is cut to fit, so 100 rows always fit
a response. A page past the last one shows "Nothing on this page" with
a link to the first. The pager is hidden while there is only one page.

**Columns you choose** (`js/columns.js`, `js/colmenu.js`). The
**Columns** button at the top right of the table opens a panel with
every column: a checkbox shows or hides it, the handle drags it to
another place (the up and down buttons do the same from the keyboard),
the presets *Compact* (issue, where, when),
*Standard* (the default) and *Everything* set them in one click, and
*Reset columns* goes back to the standard set, order and widths.
Issue can't be hidden; it stays first, and its row carries the
severity colour strip and the level in words. Each heading also has a menu (its ⋮ button,
shown on hover or focus, or a right-click on the heading): the two
sort directions, Hide column, Move left, Move right. It stays open
while the table updates. A
heading's right edge drags to resize the column (56 to 640 px; arrow
keys on the focused edge resize by 16 px; a double-click fits it to
what the page shows). Columns nobody resized fit their content (the
short ones) or take a share of the table (namespace, object); the
title takes the rest. When the chosen columns can't fit, the table
scrolls sideways inside its frame, never the page. Over 900 px wide
the page is one screen high: the head and filters stay put and only the
table scrolls, its headings on top (`KW.scrollBox` in `js/core.js`;
the kept place, the live bar and `j`/`k` follow the table's scroll).
Narrower, the page scrolls as a whole. Columns, order and widths are kept in
this browser (`cols`, `order`, `widths` in `kwatch.view`) and in each
saved view. Below 700 px, where rows are cards, the same columns are
the lines of each card.

**Filters and counts.** The search box (with the shortcuts below), the
multi-select pickers **Namespace**, **Kind**, **State**,
**Acknowledged** and **Stopped watching** (shown on Resolved and All,
and on Active only while a value is picked: only resolved issues stop
being tracked), the **Started** picker (one choice: any time, today,
over a day ago), on Resolved and All the **Resolved within** picker,
and the severity chips. Every filter that is a set of values takes
several: values of one filter are OR-ed, filters are AND-ed. The
severity chips are toggles; each one on shows a check mark, and
several can be on at once; a level with no issues is hidden unless it
is on. A picker's button reads "All namespaces" with nothing picked
and "Namespace" with how many values are picked otherwise (its tooltip
lists them); the values show once, as chips under the bar. Its panel
(`js/dropdown.js`) has a search box for long lists, a checkbox per
value with how many issues it would show, *Select all* (what the
search shows) and *Clear*; it applies each change at once. Keys: Down
opens it, the arrows, Home and End move, Space or Enter toggles, Tab
stays inside it, Esc (or a click outside) closes it and returns to the
button. The state picker offers Happening now, Confirming, Keeps
coming back and Looks better, plus Resolved on All (on Resolved it is
hidden): the Active / Resolved / All switch stays the quick top-level
choice. Namespaces come from the namespace facet (the 50 busiest, with
counts) and kinds from the kind facet (the 20 busiest); values picked
stay listed. At most 100 values are drawn at once; the search finds
the rest. The counts are over the
whole filtered list, each counted without its own filter. Quiet
appears when there are quiet issues.

The values of the pickers in use show as chips under the bar
("Namespace: team-1 ×", "Acknowledged: No ×", in the pickers' own
words), after how many issues match; × removes that one value and
*Clear all* every filter (status, order and page size stay). The
search text, the severity chips and the start time show in their own
controls, so each filter shows once. Typing waits 300 ms before it
asks the server, a newer request cancels an older one, and an answer
for an older view is ignored; the box keeps what you type, spaces
included, while the list catches up.

**Dropdowns** (`js/selectmenu.js`). Every single-choice picker (start
time, resolved within, the sort picker under 700 px, rows per page,
the View options pickers, the notifications level, the log container)
is the site's own dropdown, drawn like the multi-select ones: body
font, input radius and border, a check on the chosen value, the card
border, light and dark. The native `<select>` stays in the
page, hidden, and keeps the value, so code and the address read and
set it as before; a button with a listbox (arrows, Enter or Space,
Esc and Tab close and return focus) replaces its look. A select added
to the page later is picked up by itself.

**Quick views** are one-click presets: *Not acknowledged*, *New
today*, *Going on over a day*, *Cleanup* (leftovers,
`bucket=cleanup`), *Recently resolved* (resolved in the last 24
hours), *Ongoing* (open for over a day and unchanged since,
`bucket=ongoing`) and *Stopped watching* (resolved issues kwatch gave
up following while they were still failing), in that order of
priority; the Urgent severity chip
shows only urgent issues. They only set filters, so they show in the
address; Ongoing and Cleanup show as the chip "Only: Ongoing (over a
day, unchanged)" or "Only: Cleanup (leftovers)". The Active list has
no tabs: with no filter it shows every active issue. The view shown is
highlighted; clicking it again (or *Clear all*) shows every active
issue again. A saved view that changes nothing (no filter, the
default status and order) is never shown as the one in use.

**View chips and the Views menu** (`js/quickviews.js`,
`js/viewsmenu.js`) end the search row, so they show without opening
Filters; on a phone they take their own line. At most three
*suggested* quick views come first, each with its count: the first
three in priority order that have issues (`presetCounts` of the list
API, counted by the server with the list's own filter); one with no
issues is left out. Without counts (an older server) the first three
show, without numbers. Then at most three saved views: the default
first, then the most recently used (`used` in each view, set when it
is opened or saved; a view kept before that sorts last, in saved
order). The view shown always keeps its chip, in place of the third.
With no saved views and nothing to suggest, only the Views menu shows.
**Views** is one button (a `KW.popover` menu, `role="menu"`) listing
every saved view (the default marked "default"), every quick view with
its count, "Save current view…" (View options, at the name box) and
"Edit views" (View options, to rename, update, delete or pick the
default; on a phone the panel opens there too). Enter or the down
arrow opens it on its first entry; the arrows, Home and End move;
Enter or Space picks; Escape or a click outside closes it (Escape
gives the focus back to the button); Tab leaves it. The status switch
stays a filter like any other: there are no status tabs.

**Search shortcuts** (`js/searchq.js`). The search box takes plain
words (each must be found: in the title, namespace, object, ID or
cause) and these shortcuts; "Search shortcuts" under the box lists
them:

| Shortcut | Keeps | Applied by |
|:--|:--|:--|
| `ns:staging` | that namespace (repeat for several) | API `namespace` |
| `kind:deployment` | that kind of root object, any case, dots and digits as in `?kind=` | API `kind` |
| `is:urgent`, `is:attention`, `is:low`, `is:quiet` | that alert level | API `severity` |
| `state:open`, `settling`, `flapping`, `recovering` | that state | API `state` |
| `state:resolved` | resolved ones, on All | API `state` |
| `age:>1d`, `age:<2h` | started over / within that long ago (`m`, `h`, `d`, `w`) | API `startedBefore` / `startedAfter` |
| `is:acked`, `-is:acked` | acknowledged, or not | API `acked` |
| `is:stopped`, `-is:stopped` | stopped watching, or not | API `stopped` |
| `is:new`, `is:changed` | marked New / Changed since your last visit | the page (this page only) |
| `"out of memory"` | those words together | API `q` |
| `-word`, `-"two words"` | issues that don't mention it | API `exclude` |

A shortcut combines with the pickers: both narrow the list. An unknown
prefix (`foo:bar`) or value (`state:bogus`) is searched as plain text.
`is:new` and `is:changed` are the only filters the server can't apply,
because what you have seen lives in your browser; they filter the page
shown and the table says so.

**New since your last visit** (`js/visits.js`, `localStorage` key
`kwatch.visits`, this browser only; the page keeps only the issues of
the list shown last). For each issue the browser
remembers the severity and repeat count it last showed you. An active
issue is marked **New** when it started after this browser began
keeping track (or after the last "Mark all seen") and you haven't
opened it, and **Changed** when it is more urgent than when you last
saw it, or failed again since (the mark's tooltip says which); the mark
sits after the title. The line under the quick views counts the marks
on the page shown; opening an issue (its page or the drawer) marks it
seen and *Mark all seen* marks the page. The first visit
marks nothing, and issues gone for 8 days are forgotten.

**The preview drawer** (`js/drawer.js`, `js/incpanel.js`). The drawer
shows the issue page's summary card (header, stepper, notes row and the
five summary rows): `detail.js` has one renderer (`KW.renderIncident`)
and `incpanel.js` loads and refreshes an issue for both, so the page and
the drawer never differ. In place of the tabs it has "On the full page:
Timeline (1) · Impact (3) …", each opening the issue page at that tab. Its bar has
Previous / Next (also `j` / `k` and `[` / `]`) through the rows of the
table page shown ("3 of 50 on this page"; at the end of the page they
stop, the pager moves on), "Open full page" (a real link to
`/issues/<id>`) and Close (×, Esc, or a click beside the drawer). The
table keeps its filters, page, scroll and rows underneath. The address
says which issue is open, `/issues?status=active&open=<id>`, so the
link can be shared and opens the drawer; opening adds a history entry,
so Back closes it, and Previous / Next replace it. Focus stays inside
the drawer while it is open and goes back to the issue's row when it
closes. Under 900 px wide the drawer covers the screen. The table's
live updates keep running behind it (rows update in place, a new order
waits for "Show"), and the drawer's issue reads again on its own, every 60 s
while the live stream is connected (a change to it is read sooner) and
every 30 s without the stream.

**Updated without moving what you read.** The issue page and the
drawer take a newer reading in place, keeping the tab, the open folds
and the scroll position, and wait only while text in them is selected
or a control is focused from the keyboard (see "Tabs, live updates and
copy buttons"). The table does not update its cells while text in it
is selected.

**Back to the same place** (`js/place.js`, `sessionStorage` key
`kwatch.place`, this tab only). When the table is left, its address,
scroll position and the row last focused or opened are kept. Coming
back to the same address (Back from an issue page, its "← Issues"
link, or a reload) scrolls there again and focuses that row. Without
`sessionStorage` it works until a reload.

**Search matches** (`js/highlight.js`). When the search has plain words
or quoted phrases (not shortcuts like `ns:` or `-word`), each match is
marked in the table's issue, namespace and object cells and in the
drawer's title, ignoring case. The marks are built as text nodes and
`<mark>` elements and found with `indexOf`, so any character is safe.
A long title whose first match would be cut off starts with "…" a
little before it, so the match shows; a row that matched only by its
likely cause says "in the cause" after the title.

**Previous / Next on the issue page** (`js/incnav.js`). When the table draws, it
remembers its address, its page and its issues in the order shown
(`sessionStorage` key `kwatch.listnav`, this tab only). An issue opened
from it shows "← Previous · 26 of 4,812 · Next →" above the issue and
walks the same filtered, sorted order with the buttons or
`[` / `]`; at the end of a page it reads the next (or previous) page
from the API and goes on (only the latest such read opens an issue,
and only while the reader is still on the issue it started from; a
failed read leaves them there). A click with Cmd, Ctrl, Shift or Alt
is left to the browser. Its back link returns to the exact table,
page included. An issue that isn't in the list, or a tab without one,
shows no bar; without `sessionStorage` it works until a reload.

While the drawer is open it takes every key, wherever the focus is: Esc
closes it, `j` / `k` and `[` / `]` move, Tab stays inside, and `/` and
`?` do nothing (they would act on the page behind it). When a redraw
removes the focused element, focus goes back to the drawer. Opening an
issue in it, or moving to one, marks it seen like opening its page
(`KW.visits.opened`). An answer for an older read never replaces a
newer one.

**Keyboard.** `/` searches, `j` / `k` move down and up the rows (or to
the next and previous issue in the open drawer), `[` / `]` move through
your list on an issue page and in the drawer, Enter opens the issue in
the drawer and Esc closes it. `?` opens the help beside the logo, which
lists every key (see "Keyboard" above); Esc closes it.

### The address

Everything that shapes the table is in the page address
(`js/listquery.js`), so a view can be bookmarked or pasted and opens
the same way for anyone. A link always wins over this browser's
defaults and saved views.

| Query | Meaning | Values |
|:--|:--|:--|
| `status` | which issues (always written) | `active`, `resolved`, `all` |
| `q` | search text with shortcuts, at most 200 characters | any text |
| `severity` | alert level, repeatable | `page`, `notify`, `digest`, `silent` |
| `namespace` | namespace, repeatable | a Kubernetes namespace name |
| `kind` | kind of root object, repeatable | lower case: `deployment`, `node` ... |
| `state` | state, repeatable; Active and All | `open`, `settling`, `flapping`, `recovering`; `resolved` on All |
| `acked` | acknowledged, repeatable | `true`, `false` |
| `stopped` | kwatch stopped watching it, repeatable | `true`, `false` |
| `age` | when it started | `today`, `day` (over a day ago) |
| `since` | Resolved and All: resolved within | `24h`, `72h` (default: 7 days) |
| `sort`, `dir` | order | `severity`, `title`, `namespace`, `object`, `status`, `started`, `last`, `duration`, `repeats`, `acked`; `asc` / `desc` (the old `sort=recent` is `last`) |
| `page`, `pageSize` | the page | from 1; `25`, `50` (default), `100` |
| `like` | issues with the same error as this one (a chip "Similar to: <title> ×") | an issue ID |
| `node` | issues on that node, repeatable (a chip "Node: <name> ×"; the Overview's "Nodes with the most issues" links here) | a node name |
| `mode` | issues of that kind of failure, repeatable (a chip "Failure: Image pull ×"; the Overview's "Top causes" links here) | a failure family: `ImagePull`, `CrashLoop`, `OOMKilled` ... |
| `open` | the issue shown in the drawer; not a filter, never sent to the API | an issue ID |

A repeatable filter is written once per value
(`namespace=team-1&namespace=team-2`); the old forms, a single value or
comma-separated values (`namespace=a,b`), still open the same view and
are written back in the new form. Old links keep opening: `group` is
ignored, `offset` and `limit` become the page and its size, and
`sort=recent` is `last`. A value the page doesn't know is
dropped from the address and never sent to the API, so a mistyped link
shows the table instead of an error. A click or a choice adds a browser history entry, so Back undoes
it; typing in the search box replaces the current entry instead.

### One view per loop

Every endpoint that shows issues (the list, the Overview, an issue's
page, Activity, live updates, browser notifications and the release
look) reads one published view of the incidents (`incident.View`). The
decision loop builds it once per iteration, after it decided, and
swaps it in whole; a request never takes the incident manager's lock
and never copies the incidents, so it never waits for the loop. Two
answers read from the same view agree on every title, count and time;
the `X-Kwatch-Revision` header on the list, the Overview, Activity and
an issue's page names the view they came from. The old problems come
from the same view, so an object is either an issue or an old problem,
never both. One count says how often an issue came back: `repeatCount`
is its openings kept less the first (reopens, recurrences and silent
returns alike), the "failed again N times" of the list and the issue
page and the repeat count of the Overview's trends.

### Live updates on a busy cluster

The table reads the list when the live stream (see "Live push") says
incidents changed, at most once every 5 s, and otherwise every 60 s;
without the stream it reads it every 20 s while the tab is shown (not
while it is hidden). Each read sends the list's `ETag` back: when
nothing changed the server answers `304` with no body. When the list
did change:

- rows already shown update their cells in place (a thin mark shows
  which), and a row that left the list is dimmed and struck through;
- new rows and a new order are drawn at once only when you are on the
  first page, at the top, with no row focused and haven't touched the
  page for 10 seconds;
- otherwise a bar at the bottom of the screen (never over the table
  heading) says what changed, "2 new urgent · 3 new · 12 changed ·
  Show"; Show draws the new list. Nothing moves under the reader until
  then.

The counts, the chips and "Showing 1–50 of 4,812" always update at
once. While the drawer or a column menu is open, or text in the table
is selected, a new order waits for "Show" too. There is no pause: the rules above already keep rows still while
someone reads, and the freshness line ("Live · updated 5 s ago") says
when the list was last read.

Worst case, thousands of issues that change every few seconds: the
server builds the list in about 10 ms for 5,000 issues, a page is at
most 100 rows and 64 KiB, the browser draws only that page, every poll
of an unchanged list is a `304`, and the reader decides when the rows
move.

### View options and saved views

**View options** (a plain popover button beside Columns, above the
table: `js/voptsui.js` builds it, `js/viewopts.js` wires it with
`KW.popover`; not a `<details>`; Escape or a click outside closes it
and returns the focus) sets,
for this browser: density (comfortable or compact) and what a bare
`/issues` opens with (status and order). Rows per page is the pager's
control under the table (it is kept for the next bare `/issues`).
Local or UTC times, the theme, text size and high contrast are in the
sidebar's Settings (`js/settings.js`), on every page.

**Theme** is System, Light or Dark (`theme`: absent, `light` or `dark`
in `kwatch.view`). `js/look.js` sets `data-theme` on `<html>` for a
picked one; `tokens.css` applies the dark tokens under
`prefers-color-scheme: dark` unless `data-theme="light"`, and always
with `data-theme="dark"` (`look.css` does the same for high contrast).

**Text size and contrast** apply to every page. Text size is Small,
Normal, Large or Extra large (`text`: `s`, `m`, `l`, `xl` in
`kwatch.view`): the root font size is 87.5 %, 100 %, 112.5 % or 125 %
of the browser's, and every font size and the widths that hold text
(sidebar, popovers, drawer) are in `rem`, so the table, drawer, chips
and dropdowns grow together. High contrast (`contrast: "more"`) uses
stronger text and border colors in light and dark, no faded or muted
text and thicker focus rings (`look.css`); its text is at least 7:1 and
its borders 5:1 against the page and surfaces (WCAG AA, mostly AAA).
`js/look.js` is the first script of the page and is not deferred: it
reads `kwatch.view` and sets `data-text` and `data-contrast` on
`<html>` (and `data-theme`) before anything is drawn (the CSP allows it: it is a file,
not inline code). Reset to defaults resets them too. The columns
live in one place, the Columns panel; View options links to it.

**Saved views.** "Save this view" keeps the current filters, search,
order and columns (which show, their order and widths) under a
name (up to 20). Up to three show as chips at the end of the search
row and all of them in the Views menu (see above); a click puts back
both the filters and the columns. In View options each can be opened, updated ("Update view":
the filters and columns shown now replace the saved ones, keeping its
name and default mark), renamed, deleted or marked "Open by default",
which `/issues` without a query then opens, with its columns, once a
session (the first bare `/issues` of the tab, `sessionStorage`); later
bare visits keep the columns and widths the reader set since and open
with the stored options. A click on the view applies it again. A view
saved before views kept columns has none and leaves the columns shown
as they are; a view without widths never wipes the widths dragged. When the browser's storage is full, saving says "Couldn't
save: browser storage is full." A link with a query always wins. **Reset to defaults** puts
the view options back (Local times included) and unmarks the default
view; saved views stay.

All of this, and the Local / UTC choice, is kept in `localStorage` (key
`kwatch.view`; the old `kwatch.tz` is still read) and read on every
page: the Overview, the table, the issue page and the trends' `tz`
(notifications name no times). Not cookies: the dashboard keeps no
per-person state on the server, and these settings never need to reach
it, so a cookie would only add bytes to every request. Without
`localStorage` (private mode, blocked storage) the options work until
the page is reloaded.

### The list API

`GET /api/incidents` serves the table (and the Overview, the badge and
notifications). Repeated keys are OR-ed, different keys AND-ed:

| Parameter | Meaning |
|:--|:--|
| `status` | `active` (default), `resolved` or `all` |
| `severity` | `page`, `notify`, `digest`, `silent`; repeatable |
| `state` | `open`, `settling`, `flapping`, `recovering`, `resolved`; repeatable |
| `namespace`, `kind` | repeatable; `kind` is the root's kind, any case |
| `acked` | `true` or `false` |
| `stopped` | `true` or `false`: resolved issues kwatch stopped watching while they were still failing (`stoppedTracking` on the item) |
| `q`, `exclude` | search terms, repeatable: every `q` must match, no `exclude` may (at most 10 terms and 200 characters in all; more answer `400` "Too many search words: 10 is the limit.") |
| `since` | resolved within a Go duration (`24h`); bounds resolved issues only |
| `startedAfter`, `startedBefore` | started within / before a Go duration back from now (`90m`, `24h`) |
| `sort`, `dir` | `severity`, `title`, `namespace`, `object`, `status`, `started`, `last`, `duration`, `repeats` or `acked`; `asc` or `desc` (default: the field's own direction) |
| `page`, `pageSize` | page from 1 (default 1); size `25`, `50` (default) or `100` |
| `like` | one incident ID: only the other incidents with the same error (see "Similar issues"); an ID kwatch no longer holds matches nothing |
| `node` | node names, repeatable: incidents about that node, or whose pods run on it (from the live inventory; without it nothing matches) |
| `mode` | failure families, repeatable: the first part of the incident's failure mode (`ImagePull` matches `ImagePull.Registry`); letters and digits only |
| `presetCounts` | `true` adds `presetCounts` to the response (see below); `false` or absent leaves it out |
| `todayStart` | how long ago the reader's day began, a Go duration (`14h30m`): where "New today" counts from in `presetCounts`; midnight UTC without it |

Without a severity filter, quiet (`silent`) active issues are left out.
Without a sort the order is kwatch's (see "Sorting"); every order ends
with the issue ID, so two reads of an unchanged list give the same
pages.

The response is `{incidents, total, page, pageSize, totalPages,
facets, modeLabels, presetCounts}`. `presetCounts` (optional, only
with `?presetCounts=true`; older servers never send it) maps each quick
view of the Issues page (`unacked`, `today`, `long`, `cleanup`,
`resolved`, `ongoing`, `stopped`) to how many issues a click on it
would show, whatever the request's own filters: the server runs each
view's query through the list's own filter (`listpresets.go`), so the
numbers match the list it opens. `incidents` is the page; a page past the last is empty, with
the real `total`. `modeLabels` maps each requested `mode` to its plain label
(`{"CPUHigh": "CPU high"}`), which the page uses for the "Failure: …"
chip. `facets` has `severity`, `state`, `namespace`, `kind`,
`acked` and `stopped` (`true` / `false`), each a map of value to how many issues
of the filtered list have it, counted without its own filter (`state`
also without `status`, so it gives the size of each list; `severity`
leaves out the active quiet issues the list hides without a severity
filter, so it adds up to `total`); `namespace`
and `kind` hold the 50 and 20 busiest. Each item carries `rev`, a hash
of what its row shows. A list item never passes 590 bytes: its title
and cause are cut to 200 characters (the issue page has them whole),
then its free text is halved until it fits, so a full page of 100
always fits the 64 KiB response limit. The response carries an `ETag`
of its body; `If-None-Match` with it answers `304`. A value the API
doesn't know answers `400` (see "Errors").

### Errors

Every `400` from the dashboard API has the same body: `{"error", "param",
"term"}`. `error` is a plain sentence the page shows as it is, `param` the
query key at fault and `term` the offending value, cut to 64 characters
(the key itself when the whole key is wrong, such as `q` for a search
that is too long). Examples: "Too many search words: 10 is the limit."
(`q`, with the 11th word), "The search is too long: 200 characters is
the limit.", "Unknown failure type: Bogus." (`mode`), "Not a length of
time: \"soon\". Use a number and a unit, like 24h.", "Unknown state:
\"x\". Use settling, open, recovering, flapping, resolved.", "Page size
must be 25, 50 or 100, not \"x\".". The Issues page shows the sentence with
the term marked and a "Clear filters" button. The page itself drops
values it knows are wrong (see "The address"), so these show for links
written by hand.

### Similar issues

"The same error" is the incident's failure mode (`Mode`, the stable
identity of its root finding, such as `ImagePull` or `CrashLoop`) and,
when kwatch found a likely cause, the rule of that cause
(`Cause.Rule`): both must be equal (similar.go). kwatch stores this key
on the incident when it is announced (`incident.SameErrorKey`), so a
cause found or revised later does not move it to another group; an
incident not announced yet, or saved by an older kwatch, uses the key
of its mode and cause now. The mode is used
rather than the members' reason codes because kwatch keeps it across
resolves and restarts, while members leave as they recover. An incident
with neither has no key and is similar to nothing. The namespace and
object don't matter: the point is the same failure elsewhere.

`/api/incidents/{id}` carries `similar`, how many other incidents share
the key, counted as `/api/incidents?status=all&like=<id>` lists them
(active quiet issues left out, as on every list without a severity
filter), from at most 20,000 incidents read. The issue page and drawer
link "14 other issues have the same error → see them" to that list.

## Releases in the API

`GET /api/incidents/{id}` carries `release` when a release is linked to
the issue: the release's `id`, `kind`, `namespace`, `name`, `at`,
`images` (`container`, `before`, `after`), `changed`, `actor`, `app`,
`cause`, `verdict`, `final`, `rolledOut`, `rolloutSeconds`, `stalled`,
`deadline`, `ready`, `desired`, `oldServing`, `incident`, `newest` (no
later release of the workload), `undo` (`text`, `command`, `mutating`)
and `detail` (`restartsBefore`, `restartsAfter`,
`readyBefore`, `errorLine`). `GET /api/overview` carries `releases`:
`{total, bad, badIncidents, wrong}` for the last 24 hours (`bad` counts
regressed, failed and down; `wrong` is up to five of them with `id`,
`kind`, `namespace`, `name`, `at`, `verdict` and `incident`).
`GET /api/incidents?release=bad` lists the issues caused by a release
that went wrong in the last 24 hours.

## Activity API

The Activity page (`js/activity.js`, see "Activity", from
`GET /api/activity?since=1h|24h&untold=1`, default `1h`; Last hour /
Last 24 hours) lists, newest first, at most 20 changes, each a row like
"12:31 · New · Urgent · svc-204 cannot pull its image · team-6" linking
to the issue page. With none it says "Nothing changed in the last
hour." The server derives the events from the incidents it holds, with
its own clock; quiet issues are left out:

| Kind | Shown as | From |
|:--|:--|:--|
| `new` | New | the first open time kwatch kept (`Occurrences`, else `Opened`) |
| `reopened` | Came back | every later open time, a recurrence of an earlier incident included |
| `urgent` | More urgent | every tier rise the incident recorded (`transitions` of kind `tier raised`), and, before its first transition (an incident saved by an older kwatch), the timeline note "still failing: paging again" |
| `resolved` | Resolved | the resolve time, and those of earlier occurrences (`History`); a superseded incident is not "resolved" |

A recurrence carries the opens and resolves of the incident it repeats;
the same moment of the same root is listed once. Other changes of alert
level are not timestamped by kwatch, so they don't appear. The response
is `{since, events, total, untold, withUntold, notWatching}`
(`notWatching`: the times in the window kwatch was not running, cut to
it, oldest first, left out when none; each event: `at`, `kind`,
`id`, `title`, `severity`, `state`, `namespace`, `workload`,
`workloadKind`, the root object's kind as the list shows it, left out
when unknown, and `untold`, set on a change no message reached; the
fields are the incident as it is now), `total` counting every event
listed in the window. An event is untold when no message reached it: an
opening the incident's messages never covered (an earlier occurrence
not `Heard`, or an incident never announced and never told), a tier
rise or resolve of an untold incident, the resolve of an earlier
occurrence not heard. Untold events are left out unless `untold=1`;
`untold` counts them either way and `withUntold` says whether they are
in `events`. `untold` takes `1` or `0`; another value or a repeated
one answers `400` ("Unknown untold value: \"yes\". Use 1 or 0.");
ties are ordered by ID, so an unchanged set gives the same body, which
carries an `ETag` like the list. Another `since` answers `400` ("Unknown activity window: \"2h\". Use 1h or
24h.", see "Errors").

## Trends API

The Overview's "This week" (`js/trends.js`, from `GET
/api/trends?tzName=&tz=`, read with its `ETag`) takes from it the week
before's count, each namespace's openings, Kept coming back and the
median time to resolve; its week chart comes from `/api/insights`
`days` (see "Insights API"). The server computes
them from the incidents the dashboard already holds (active ones and
those resolved within the last week), with its own clock; quiet
(`silent`) issues are left out, as on the active list.

| Card | Data |
|:--|:--|
| Issues opened per day | each incident's kept open times (`Occurrences`: first open, reopens and recurrences, at most 30 per incident), bucketed into the 7 calendar days ending today; colored by the issue's alert level now. An opening no message reached (the incident settled, recovered or moved before alerting, or an earlier occurrence that was not heard) is counted as `untold` (in `total`, in no level), never as a page or a notification |
| Busiest namespaces | open times per namespace in those days, top 5; each links to `/issues?status=active&namespace=` when the namespace has an active issue, else `/issues?status=resolved&namespace=` |
| Kept coming back | issues opened twice or more in those days, or flapping now; top 5 by openings, then flapping, then repeat count; each links to its issue and names its namespace and object (`workloadKind` as on list items) |
| Time to resolve | median and longest time from open to resolve of every occurrence (the incident's `History` and the incident itself) resolved in those days; the longest links to its issue. `resolveAlerted` is the same over the occurrences someone was alerted about; `previousWeekAlerted` counts the told openings of the week before |

`tzName` is the dashboard's zone as an IANA name (`Africa/Cairo`: letters,
digits and `/ _ - +`, at most 64 characters; the browser's zone, or `UTC`
while the page shows UTC), so days start at midnight where the reader is
and a daylight-saving change within the week is counted right. When
`tzName` is missing, `Local` or a name kwatch doesn't know, `tz` is used:
the zone in minutes east of UTC (a whole number from -840 to 840), else
UTC. The page sends both. A name that can't be a zone name answers `400`. These cards are left out until at least 2
issues opened or resolved in the week (`enough`), and a card with nothing to show
is left out. They refresh with the Overview (on each live change, else every 20 s).
The response carries an `ETag` of its body; `If-None-Match` with it
answers `304`.

Limits: kwatch keeps a resolved incident for a week
(`incident.DefaultRemember`), and a recurrence replaces the incident it
repeats, so the trends never reach further back than that. For the same
reason the week before cannot be counted completely, and the summary
says only how many opened ("17 issues opened in the last 7 days"); the
comparison with the week before ("4 more than the week before") appears
only when incidents are kept for 14 days or more and kwatch holds data
from before that week. A count is how many times issues opened, not how
many different issues.

## Watch coverage

`GET /api/coverage` answers what kwatch watches, from the sources it
already runs (no API call per request), `503` while the pipeline is not
running; the body carries an `ETag` like the list. On the kwatch page,
"What kwatch is watching" (`js/ovcoverage.js`; the totals from
`/api/kwatch` `coverage`, and folded under them, read with its `ETag`,
"What it can't read, and the permission to add") says when kwatch finished reading the
cluster, the namespaces watched and left out (20 names shown, then
"+N more"), how many kinds it watches and has fully read, and the kinds
it can't read, hasn't read yet or doesn't watch, each with a plain
reason ("kwatch isn't allowed to read them (its role lacks
permission)", "not served by this cluster"). The body:

| Field | Data |
|:--|:--|
| `namespaces` | the namespaces the inventory holds, split by the namespace scope (`namespaces`, excluded namespaces and the namespace selector): `watched` and `excluded` counts, `watchedNames` and `excludedNames` (sorted, at most 50 each, `truncated` when cut), and `all` when nothing narrows the scope |
| `kinds.watched`, `kinds.synced`, `kinds.byMode` | running watches (typed informers and discovered kinds), how many hold their whole list, and the count per watch mode (`full`, `hashed`, `status`, `metadata`) |
| `kinds.typed` | every typed watch: `kind` (`pods`, `deployments.apps`), `mode`, `required`, `synced` (false too when the API refused it after it synced) |
| `kinds.unreadable` | kinds the API refused (`permission_denied`): kwatch's service account lacks the RBAC grant |
| `kinds.unsynced` | kinds whose first list is pending, timed out or failed (`cache_sync_pending`, `cache_sync_timeout`, `cache_sync_failed`) |
| `kinds.notWatched` | kinds turned off by configuration (`disabled_by_config`), not served (`api_unavailable`), over the watch budget (`watch_budget_exceeded`) or over their object cap (`object_cap_reached`) |
| `kinds.reasons` | the count of every gap by reason, including those the lists leave out |
| `syncedAt` | when every kind first finished its initial list (or gave up on it); absent while kwatch is still listing |
| `discoveryComplete` | false when the last discovery of the API's kinds was partial |

Each gap is `{kind, reason, detail, required, optional, rule}`,
`detail` a short sentence; each list holds at most 50 entries
(`kinds.truncated` when cut; the discovered kinds are already capped by
the dynamic source). `kindTotals` (`unreadable`, `optional`,
`unsynced`, `notWatched`) is the full count of each list, which the page
uses for "+N more". `optional` marks a refused kind kwatch's checks
don't need, such as a custom resource: the default least-privilege role
leaves it out on purpose. The page counts those apart ("40 optional,
not in kwatch's role"), lists the needed ones first, and only the
needed ones turn the bar amber, the "Permissions complete" check and the
kwatch link's dot. For a `permission_denied` gap, `rule` is the
ClusterRole rule that would allow it (`apiGroups`, `resources`, verbs
`list` and `watch`), none for a kind named like a credential, and
`kinds.missingRules` holds one such rule per API group, for the listed
kinds only. The page turns them into a "Permission to add" box with the
YAML to copy ("Add these rules to kwatch's ClusterRole, or use
rbac.mode=full in the Helm chart"), and says when the rules cover fewer
kinds than kwatch can't read. It is the same state `/health` reports as
`coverage`, with names; the reason codes are the same in both.

## kwatch itself

`GET /api/status` also says how kwatch itself is doing. `self` (left out
while no pipeline session runs) has:

| Field | Data |
|:--|:--|
| `startedAt` | when this session started |
| `lastStop`, `restarts` | how the previous session ended (`at`, `reason`, `text`: the reason in plain words, and `stoppedAt` when known), and the restarts of the last 24 hours, newest first (see "Restart reasons" in docs/production-operations.md). Reasons: `graceful_shutdown`, `leader_handoff` (lost the API server or the state lock), `internal_failure`, `oom_killed`, `eviction`, `node_disruption`, `deployment_rollout`, `api_unavailable`, `unknown` |
| `lastApiContact` | the last time kwatch reached the API server (needs leader election) |
| `stateFileBytes`, `outboxPending` | the state file's size and the messages accepted but not sent yet |
| `dashboardLinks` | `on`, and the `address` the alerts link to, or the `reason` links are off (`no_route`, `port_mismatch`, `unusable_address`, `routes_forbidden`) with `text`, a plain sentence |
| `podLogsForbidden` | kwatch may not read pod logs, so crash output isn't shown |
| `startup` | progress of the first read while `done` is false: `kinds`, `synced`, `objects`, `dynamicWatched`, `dynamicSynced` ... |
| `notWatching` | the stretches of the last 8 days kwatch was not running, `{from, to}`, oldest first: from each stop (its stop record, else the last liveness stamp, at most a minute earlier) to the next start, from the restart records (at most 32) |

Beside it, `failedLastHour` (left out without alert delivery) counts the
provider sends that failed or are being retried in the last hour, counted
by the minute: incident messages, summaries, roll-ups, digests and plain
messages alike, however many one incident had. On the kwatch page, the
"kwatch itself" card shows running since, last restart and why ("normal
restart", "ran out of memory", "its node went away" ...), last API
contact, messages waiting and the restarts of the last 24 hours on a
time line; failed sends show as a notice. The Overview and the kwatch
page show "kwatch is starting" with "19 of 27 kinds read · 1,180
objects" until the first read is done, and "Alert links are off" with
`dashboardLinks.text` when alerts carry no link to this page.

`GET /api/kwatch` is kwatch's own status page in one read, with an
`ETag`. Each part is absent while its source is:

| Field | Data |
|:--|:--|
| `coverage` | totals of `/api/coverage`: `watched` (running watches), `synced`, `unreadable`, `unsynced` (first list not finished; these are among `watched`), `notWatched`, `total` (`watched` + `unreadable` + `notWatched`), `allNamespaces`, `namespaces`, `excludedNamespaces`, `syncedAt`; absent while the pipeline is not running |
| `delivery` | per alert channel, by name: `{name, provider, kind, sent, failed, retrying, lastSuccess, lastError}`. The counts are the incident messages of the last `deliveryWindowHours` (24) from the send trail kwatch keeps per incident (the 512 incidents told last, 16 attempts each, so a busy day can count less); `failed` were given up or handed to the fallback. `lastSuccess` and `lastError` are the channel's own health, summaries and digests included. Every channel the delivery health knows is listed, even without sends |
| `stateFile` | `bytes` (the state file's size), `capBytes` (the size cap the compactor keeps the stored data under: 512 MiB by default) and `capKnown`; while no session runs it is absent |
| `likelyMisses` | the cause self-check's likely wrong causes of the last 7 days, newest first, at most 50: `{id, rule, root, other, change, opened, resolved, exportSince, exportUntil}`, `other` and `change` saying what changed instead, the export window 10 minutes either side of the incident |
| `resources` | kwatch's own container, read from its cgroup (v2, else v1) every 15 s, so it needs no metrics-server and no extra permission: `memory` `{used, limit, goUsed, goLimit, cache, level}` (`used` is the container's, file cache included; `goUsed` the memory the Go runtime holds and `goLimit` its limit; `cache` the file cache in `used`; `level` "", "warn" or "bad" judged on `goUsed` against `goLimit`, else `limit`: warn from 80% and bad from 95%, left below 70% and 90%, each change held for 3 minutes of samples, so it does not flap), `cpu` `{cores, limitCores}` (use between the last two samples; absent until there are two), `disk` `{used, total}` of the volume that holds the state file, and `stateFile` as above. `limit` and `limitCores` are absent when the container has none; a part kwatch can't read is absent, and `resources` is absent when nothing is known. `disk` and `stateFile` need a state file |
| `nonProduction` | true when `app.environment: non-production` is set: nothing in the cluster pages, every incident is capped at Needs attention |
| `restarts24h`, `outboxPending` | the restarts of the last 24 hours and the messages waiting, as in `self` |
| `failedSendsLastHour` | as `failedLastHour` |
| `heartbeat` | the heartbeat's `state` (`not_configured`, `waiting`, `ok`, `failing`), `intervalSeconds`, `lastPing`, `lastFailure`, `failure` (`unreachable`, `rejected`) and `httpStatus`; absent before a session publishes it |

## Overview API

`GET /api/overview` is the top of the Overview in one read, with an
`ETag` (`304` on `If-None-Match`), `503` while the pipeline is not
running. It reads the incidents the dashboard holds (at most 20,000).

| Field | Data |
|:--|:--|
| `counts` | the issues not resolved by severity: `urgent` (page), `attention` (notify), `low` (digest), `quiet` (silent) |
| `lookFirst` | at most 8 active issues (not resolved, not quiet): the urgent ones nobody acknowledged first, then the newest started, then by ID; each `{id, title, namespace, kind, name, severity, state, since, acked}` (`kind`/`name` are the root object's, `title` at most 200 characters) |
| `failedSendsLastHour` | the provider sends that failed or are being retried in the last hour, as `failedLastHour` on `/api/status`; absent without delivery |
| `scalingHold` | set while pages are held because the cluster is scaling (many nodes added or removed): `{reason, since, expectedEnd}`, `reason` "Paging held: cluster is scaling", `since` when the nodes began to come and go, `expectedEnd` when the hold ends if no node changes again (the wave over plus the grace); absent otherwise |

## Insights API

The Overview's "This week" comes from `GET /api/insights?tzName=&tz=`
(both as on `/api/trends`; `js/ovinsights.js`, see "Overview"). A card
with nothing to show is left out. The server computes everything from the incidents
it holds (at most 20,000 read) with its own clock; "active" means not
resolved and not quiet.

| Field | Card | Data |
|:--|:--|:--|
| `today` | the "Today:" line | `new` (openings today, reopens included), `resolved` (resolves today, earlier occurrences included, a superseded incident not), `urgent` (urgent issues active now); quiet issues left out; hidden when all three are 0 |
| `unacked` | not drawn now (the Overview's "Look at these first" uses `/api/overview`) | `count` and the 5 newest urgent active issues with no acknowledgement; "See all" opens `/issues?status=active&severity=page&acked=false&sort=started` and "Oldest first" the same with `dir=asc` |
| `afterChange` | Started right after a change | active issues with a change they stored (`Journal.Changes`) within 30 minutes before they started: `count`, `total` (every active issue, for "3 of 8"), and the 5 newest with the changed object and what changed ("After: deployment/api image api:1.2 → api:1.3 (4 min before)"); values redacted, a data key named only |
| `undelivered` | not drawn now (failed sends show on the kwatch page) | from the persisted send trail of every incident held: per incident, provider and message kind, the latest attempt of the last 24 hours when it `failed` (gave up) or is `retrying`; `count` and the 5 newest with provider, issue and the scrubbed error (redacted, 200 characters) |
| `nodes` | Nodes with the most issues | the 5 nodes with the most active issues (the issue is about the node, or its pods run there, from the live inventory), with how many are urgent; each links to `/issues?status=active&node=` |
| `causes` | Top causes this week | the 5 failure families with the most issues kwatch holds (it keeps a week), counted as `/issues?status=all&mode=` lists them (active quiet issues left out), with a plain label ("Image pull failures", "Out of memory"; other families split into words) and how many are still active |
| `namespaces` | Namespaces with active issues | one tile per namespace with active issues: its most urgent severity and count, with `urgent`, `attention` and `low` counts, most urgent first, then most issues, then A to Z; at most 60 (`more` counts the rest). Each tile is a link to `/issues?status=active&namespace=`, in a list, with the count and severity in words, not color alone. Cluster-wide issues have no tile |
| `noisyWeek` | Noisiest this week | Absent when empty (insights_noisy.go, insights_noisy_words.go): at most 5 failures (one failing object and failure family), worst first by messages, then pages. `messages` counts the times people were told in the last 7 days (occurrences kwatch kept; digest and quiet issues left out), at least 3. `kind`: `paged_self_cleared` (paged at least twice and every page recovered on its own within 10 minutes, no fix or trigger by a person recorded, no traffic loss; acknowledgement is only extra evidence), `blips` (no page, 3 or more told and recovered on their own in under 3 minutes), else `recurring`. `advice` always says to fix the workload first. `setting` (YAML) is set only when safe: `severityByReason` (`high` for `paged_self_cleared`, else `normal`) only when the same reason is noisy on 2 or more workloads that week (the advice says how many); for one non-page workload a `silences` rule limited to its namespace, pod names and reason (the advice warns a silence hides it completely); never a silence for a page; none for traffic loss, a Service, Ingress, node or webhook root, or pages that did not clear on their own. Nothing predictive |
| `days` | the week chart | the 7 calendar days ending today in the requested zone (`tzName`, else `tz`, as on `/api/trends`, so a daylight-saving change is counted right): `{date, opened, resolved, paged, untold, resolvedAlerted}` (`resolvedAlerted`: the resolves of issues someone was alerted about); `opened` counts every kept opening (reopens included), `resolved` every resolve (earlier occurrences included, a superseded incident not), `paged` the openings that paged (an earlier occurrence that paged, or the current one while the issue is urgent and a message of it went out), `untold` the openings no message reached (settled, recovered or moved before alerting, or an earlier occurrence that was not heard; counted as `untold` on `/api/trends`, and also in `opened`, always present, 0 when none), `seconds` (how much of the day has passed) and `offSeconds` (how much of it kwatch was not running, from `self.notWatching`); quiet issues left out |
| `quiet` | not drawn now | only when nothing is active: `objects` (the inventory's size), `namespaces` and `kinds` watched (coverage) and `lastScan`, with the scope from `/api/status` in the Issues page's words: "Watching every namespace (34 namespaces now) · 2,841 objects · last checked 10 s ago · What kwatch is watching" |

The body is bounded (5 entries per list, 60 tiles, texts cut to 200
characters) and carries an `ETag`; it refreshes with the Overview.

## Live push

`GET /api/events` is a Server-Sent Events stream behind the same
sign-in as the rest of `/api/*` (`text/event-stream`,
`Cache-Control: no-store`, `X-Accel-Buffering: no` so proxies pass it
through; every event is flushed). It sends:

- `retry: 5000`, then `ready` with `{"version"}`, a fingerprint of
  every incident (its rows fingerprinted redacted, as the API shows
  them, so the version says nothing about a redacted secret);
- `changed` with `{"version", "ids", "more"}` whenever incidents
  change: the IDs added, removed or changed since the stream's last
  event (what a row shows, the messages sent, the timeline length and
  the members), at most 50, sorted; `more` when there were more, or the
  stream fell behind the last 32 changes, so the page reads everything
  again;
- `ping` every 25 s;
- `signedout` (empty data) right before the stream closes when its
  sign-in is no longer valid.

How it learns of changes (`live_hub.go`): while a stream is open, each
stream's 2 s ticker asks the hub to compare the incidents, which it does
at most once per 2 s and only after the engine ran again (`NoteScan`,
called on every loop of the engine); the hub has no goroutine of its
own and forgets everything when the last stream closes. At most 50
streams are open at once (the 51st gets `503` with `Retry-After: 30`),
and at most 3 from one client, a valid session or, for the bearer token
(or a cookie that is not a valid session), an address (the 4th gets `429` with `Retry-After: 30`);
a stream ends when the client leaves, when the server shuts down (the
shutdown closes them, so it never waits for them), when the sign-in is
no longer valid (checked every 2 s, after a last `signedout` event) and after 72 heartbeats
(30 minutes), after which the browser reconnects. Each write has its
own 10 s deadline, so the server's write timeout doesn't cut the
stream. The Content Security Policy needs no change: `connect-src
'self'` allows the same-origin `EventSource`.

The page (`js/refresh.js`) opens one stream per tab, closes it while
the tab is hidden and opens it again when it is shown. On `changed`,
every view's reader runs (at most once per 5 s; changes that come
faster are read together): the table page, the Overview and
the open issue, each with its `ETag` where it has one. A reader may
pass `wants(ids)` to `KW.poller` to run only for the incidents it
shows. While the stream is connected the readers run on their own only
every 60 s, as a safety net. Fallback: without `EventSource`, or when
the stream is refused (`401`, `503`, a proxy that blocks it), fails,
or says nothing for 60 s (a proxy that buffers it), the readers go back
to their own interval (20 s); a closed stream is tried again after 30 s,
then longer, up to 5 minutes; showing the tab again does not cut that
wait short. When the stream (re)connects, a reader that ran in the
last 5 s does not run again, and a reader never starts a second read
while one is out (it runs once more after it). On `signedout` the page
shows the sign-in at once and does not reconnect. Every stream message counts as a successful read for the
offline banner and the freshness line, so "updated just now" stays
true while the stream is quiet.

## Access and limits

- **Failure limit.** A wrong password or bearer token counts against
  the client: 10 a minute, then `429` with `Retry-After` until the
  minute ends, even for a right one, so a lucky guess cannot get in.
  Each sign-in and each bearer request reserves its attempt before it
  is checked (a right one gives it back), so many slow requests sent at
  once cannot all slip past the limit. A valid session cookie always
  works, even beside a wrong bearer token, and a stale one never
  counts. Only an `Authorization: Bearer` header (the scheme in any
  case) is a bearer token; any other scheme is ignored. The limiter
  remembers at most 10,000 clients a minute; more share one bucket.
- **Sessions across restarts** (`session.go`, `session_store.go`). A
  cookie is signed with a key derived from a seed, the password and the
  token. While kwatch holds its state file the application attaches it
  (`Server.SetSessionStore`, key `dashboard.sessions`): the seed, a
  PBKDF2 digest of the password and token, and per session the SHA-256
  of its ID with its expiry are kept, and a session is valid only while
  its record is there. So a restart keeps everyone signed in, signing
  out deletes the record (also for later restarts), a new password or
  token (`SetCredentials`, or a restart with other ones: the digest
  differs) drops every record, and at most 1,024 are kept (a new
  sign-in ends the one closest to expiry). The first attach in a
  process adopts the stored seed, so sessions signed in before it end;
  a later attach writes what the process holds. Without a state file
  (a standby, an unreadable store) the seed is drawn at each start and
  sign-outs are remembered in memory, as before: a restart, like a new
  or reset state file, signs everyone out and the sign-in page says
  kwatch restarted. A password session is never logged; a single
  sign-on session is logged by its owner's email (below).
- **Single sign-on** (`sso*.go`, `session_user.go`; off unless
  `dashboard.auth` is set). `AuthOptions` hold the allow rules, the
  OpenID Connect settings and the trusted-proxy settings. A sign-in by
  OIDC (`/auth/oidc/login`, `/auth/oidc/callback`, `https` only) uses
  the Authorization Code flow with PKCE, state and nonce kept in a
  signed `kwatch_oidc_flow` cookie (10 minutes, `SameSite=Lax` so it
  survives the provider's redirect, path of the callback only), then
  verifies the ID token (go-oidc: signature, issuer, audience, expiry)
  and the nonce, applies the allow rules and issues kwatch's own session.
  Such a session carries one more payload byte (`flagSSO`), so it is told
  from a password session by its signed bytes; its `Identity` (email,
  name, groups, method, a reserved `Roles` list) lives beside the record
  in the state file (`users`), never a provider token. The rules are
  checked again on every request. A trusted proxy's identity is read per
  request (`sso_proxy.go`; AWS ALB tokens in `sso_alb.go`) and only from
  `dashboard.trustedProxies` peers; from other peers its header is
  dropped. Every header it reads must have exactly one value; header mode
  also needs single-address peers (`sso_peers.go`) and may check a shared
  secret header. The ALB key fetch, the OIDC discovery and the refusal log
  never hold a lock over the network (`sso_flight.go`: one call per key). `GET /api/me` says who is signed in (`email`, `name`,
  `method`, `canSignOut`) and the sidebar shows it; Sign out is hidden when
  `canSignOut` is false (a proxy signs people out). The phone menu is the
  same element as the sidebar's, so one `hidden` covers both
  (`TestBrowserPhoneMenuHidesSignOutForProxyUsers`). The signed-out
  answer of `GET /api/session` adds `auth` (`password`, and `sso` with the
  button's `name` and `url`) only when single sign-on is configured, so
  the sign-in page shows "Sign in with NAME" and/or the password form.
  Refusals send the browser to `/signin?reason=sso_denied`,
  `sso_failed` or `sso_expired`; the cause is only in the log.
- **Asking whether you are signed in.** `GET /api/session` is the one
  `/api/*` route that does not answer `401` to a visitor with no
  credentials: the sign-in page asks it on every load, and a `401`
  would show as a console error. With no bearer token and no valid
  session cookie (none, expired, signed out or made up) it answers
  `200` with `{"signedIn": false}` and nothing else, and it does not
  count against the failure limit. A valid session answers `204`. A
  request that carries an `Authorization: Bearer` header goes through
  the usual check, so a wrong token still gets `401` and counts. Every
  other `/api/*` route still answers `401` when signed out. The answer
  is `Cache-Control: no-store` like every other.
- **Behind a trusted proxy** (`dashboard.trustedProxies`), the client is
  the address the proxy appended to `X-Forwarded-For` (a value that is
  not an IP address is ignored and the peer is limited instead), and
  only that client is limited: guesses from some clients never lock out the
  others. Failures through one proxy are counted only to log a warning
  ("many dashboard sign-in failures through one proxy") when 100 come
  in a minute. Without `trustedProxies` behind an Ingress every client
  shares the proxy's address and its one limit.
- **Shared mode** (`dashboard.trustedProxies` or `dashboard.tls` set) refuses sign-in over plain http
  (`403 https_required`) and refuses the bearer token over plain http
  too (`403`, "the token must be sent over https"), except from
  loopback, which is how a `kubectl port-forward` arrives. Over https
  every response carries `Strict-Transport-Security: max-age=31536000`
  (subdomains are left alone).
- **Alert links** use the scheme signed-in requests reached each host
  with (`scheme.go`): requests that are not signed in record nothing,
  so made-up `Host` headers cannot fill or flush the 16 hosts it
  remembers, and once a host was reached over https a later plain
  request does not turn it back to http.
- **Unknown addresses.** A path outside `/api/` and `/assets/` that the
  UI does not have answers `404` with a small page in the dashboard's
  own look, titled "Not found - kwatch" (the shared stylesheet and
  brand by their hashed asset links, no script or inline style), linking
  to the Overview; `/api/*` and missing assets keep the JSON error. A path
  that can't be parsed at all (a broken escape such as `%E0%A4%A`) gets
  the same page, still with status `400`, on plain http and when kwatch
  serves TLS itself (`dashboard.tlsCertFile`).
- **Access log.** A successful read is logged at verbosity 2, and so is
  a successful (2xx) routine poll (`routinePolls` in `middleware.go`:
  `POST /api/push/status`, about every 30 s per open browser); a `401` or
  `404` at verbosity 1 (anyone can cause them at will), and sign-in,
  sign-out and the other failures at the default level. Headers are never
  logged.
- **Redaction cache.** List reads redact titles and causes through a
  cache of two generations of 8192 texts: when one fills it becomes the
  old one, and a text read from the old one moves to the new one, so a
  cluster with thousands of incidents does not redact everything again
  on each read, and the cache never holds more than 16384 texts.

## When kwatch can't be reached

Every API answer passes through `js/refresh.js`. A network failure, a
timeout or a `5xx` (or no successful read for 45 s while the tab is
shown) shows a bar at the top of every page, `aria-live="polite"`:
"Can't reach kwatch. Showing data from 12:03 (5 min ago). Retrying…"
with Try now, which reads everything on the page again. When the
browser is offline it says "You're offline. Showing data from 12:03."
The time follows the Local / UTC choice. The table, the Overview and
the issue (page or drawer) keep what they showed, dimmed a little. The
freshness line never says "Live" then: it shows an "Offline" pill and
"last updated 2 min ago" and keeps ticking (the bar's Try now is the only
one). On the Issues page, when you change a filter while kwatch can't be
reached, the rows stay those of the view before and a note says "Showing
the last list. This filter applies when kwatch is reachable." The
Overview's headline says "Can't reach kwatch — last known at 19:44"
instead of "All clear" or the counts' sentence, and its health line
says it can't tell whether alerts are getting out. The next answer
that works hides the bar.
`401` is not a failure: it goes to sign-in as before. A request the
page canceled itself (a newer search) counts for nothing.

## Look and brand

The brand tokens are `web/tokens.css`, a copy of
`kwatch.dev/packages/brand/tokens.css`; no other stylesheet redeclares
one (`look.css`'s high-contrast overrides aside). `tokens_test.go` fails
when the copy differs from the brand file (when the two repositories sit
side by side, or `KWATCH_BRAND_TOKENS` names it), when a stylesheet
redeclares a brand token, uses an undeclared `var(--x)`, holds an
`rgb()` color or a blurred drop shadow. `app.css` adds only what is the
dashboard's own: `--max-table`, `--ctl` (one 36px control height, 44px
on a touch screen), `--text-scale` and the `--t-*` sizes (the brand's
sizes times the View options text size), and `--ink-failing` /
`--ink-degraded`, the dark-mode red and amber for log lines on the
always-dark `--ink` surface (the brand has no token for that).

Signal (lime) is on the logo dot only. The active nav bar and an
updated row use `--text`; a search match is `--surface` with an
underline. No shadows: menus, the drawer and bars have a 1px `--line`
border. `--radius-pill` is for buttons; chips, counts, the switches and
filter chips use `--radius-chip`. Inputs and pickers have one border,
`--control-border`. A hover on a row or card is `--surface`; a text link
grows its underline from 1px to 2px with no color change. Information is
visible text, never only a tooltip. A tab title reads "Active issues -
kwatch", never with a count: the badge and the favicon have it, and a
"(n) " in front only ever means changes not seen yet while the tab was
hidden (`notify.js`). `KW.setTitle` takes off any "(n) " prefix first,
"(1,234) " too, so two never stack.

## What kwatch found (`round.js`)

The first section of the Proof tab (`data-fold="round"`), drawn from the
`round` part of the detail response and hidden when it is absent.
Everything in it is visible text. Each term (ConfigMap, up but failing,
cause still present, same upstream, Ingress, chain of events, kwatch
checked, failing pods read it) has its meaning in its tooltip, which
opens on focus as well as hover, and in a plain "What does this mean?"
list at the end of the block (always shown, no fold). No colour carries a meaning; the block uses the
existing tokens only.

- Where it was read: `<host:port> (from ConfigMap <name>, <KEY>)`, with
  `+N more keys` when the same address is in several keys.
- Up but failing: what Kubernetes reports (Running, Ready n/m) and the
  most frequent error line with its count, against the count before.
- Started together: workloads that began failing seconds apart, under
  the shared upstream; the Other issues list shows `same upstream` and
  `started N s apart`.
- Overlap: `N of M failing pods read it` (use, mount), only for a
  majority of at least two pods.
- Check: the read-only check kwatch ran to tell two close causes apart,
  and the two candidates.
- Cause now: for a resolved issue, `Still present` or `Recovered`,
  from a look at the cause when the page is opened.
- Chain of events: an ordered list, one step per row, in the order each
  step was first seen failing; a step without a time says `time
  unknown`. Three steps or more.
- Each part also has its own place, drawn by `roundmore.js`: Evidence >
  Logs gets "Errors per minute" (a Now/Usual table, a bar and a dashed
  "usual" rule; from the last log window against the hour before, not a
  30-minute series), Details > Why kwatch thinks this gets "Possible
  causes" (cause, score, Kept / Ruled out / Close call, up to three
  proofs, with the check), and What changed just before gets a closed
  "Read it: N, did not: M" button (`KW.reveal`) listing each failing pod, each opening
  Containers. The pod list is left out when its counts disagree with
  the stated overlap.
- Traffic impact rows list `Users reach it at`: up to 8 host/path rows,
  the ones without ready endpoints first, with ready and total
  endpoints.

## Issue page polish (R8b)

- **Heading**: `KW.issueHeading` is `KW.shortTitle` of the whole title (the
  rule the Overview and lists use); the whole title is the description
  line under it (see "Issue page"). The drawer uses the same heading.
- **"Was" means one thing**: "Was Urgent" is only a resolved issue
  people were alerted about (`KW.severityChip(sev, "Was ")`, issue
  header and Activity). A row that settled on its own (`KW.isUntold`)
  shows its level greyed on one line, `KW.settledChip` (muted
  `c-acked c-settled`, never "Was"), beside the "Settled on its own"
  mark on Issues and the issue header (Activity's verb already says
  it settled); the tooltip is `TERMS.settled.wasTitle`.
- **Copy summary** adds `Cluster:` (read from `KW.cluster`, a string or
  `{name}`, only when set), `Proof:` (`KW.proofLine`) and `Alerted:`
  (`KW.firstAlert`, or "nobody").
- **Phones**: the proof line (`.ds-raw-t`) and log lines wrap by default
  (`evidence.js` sets `.wrap` once; the toggle still works). The tab
  strip gets `.more` while tabs are off the edge (fade and arrow).
- **Who was alerted?** shows the acknowledge command (`KW.ackCommand`,
  the one of Alert status) beside "Not acknowledged yet": a command to
  copy, never a button. The Alerts line reads "Why this level" without an alert.
- **Issues 900-1100 px**: `.it-ns` (namespace) shows under the title
  while the Where column is hidden. Titles wrap with `break-word` and
  `text-wrap: balance`. Activity's time column is `nowrap`; the
  timeline's "Show every time" stamps use `KW.when` in `.tl-stamp`
  (`nowrap`).

## Tabs, live updates and copy buttons (R9)

- **Tabs**: plain words with their count; the open tab is in full ink
  with a 3px bar under it and a filled count, the others muted with a
  soft background on hover and a focus ring from the keyboard. On a
  phone one row that scrolls sideways (no scrollbar; the fade and arrow
  of `.more`).
- **The open issue updates by itself** (`js/incupdate.js`, used by
  `incpanel.js`). It used to wait behind a bar, "This issue changed.
  Show the update", whenever a fold was open or text was selected. Now
  a newer reading is drawn in place at once, as every other page is
  Live, and nothing the reader set up moves: the open tab stays (the
  tab bar is never redrawn), the open folds stay open (matched by their
  section and their summary's words), and the part at the top of the
  window stays where it was (the page scrolls by however much the parts
  above it grew or shrank). What changed (the header, a summary row,
  the notes, a section, a tab's count) gets a short highlight: a bar on
  its left and a soft background that fades in 2.6 s (no fade with
  reduced motion), and the header says "Updated just now" for 8 s;
  screen readers hear "This issue was updated." It waits only while the
  reader is selecting text in the issue or has a control in it focused
  from the keyboard (a text box, a menu, a button reached with Tab; not
  a button just clicked with the mouse): a redraw would drop the
  selection or the focus. Then one quiet line says "This issue changed.
  It updates when you finish." with "Show now", and the update applies
  by itself as soon as the selection or the focus goes. Why not keep
  the button for an open fold too: folds are opened often and stay open
  (the page used to remember a "What does this mean?" fold open), so the page
  would rarely be live; keeping the folds open across the redraw removes
  the reason to wait.
- **Copy buttons** of commands and code (`KW.copyButton` in `api.js`:
  `KW.cmd`, the proof line, the Issue ID, the "Permission to add" YAML
  and the template's `[data-copy]`): a small copy icon at the box's top
  right, beside the text and never over it, named "Copy command" (or
  what it copies) for screen readers and in its tooltip; after a copy a
  check shows for 1.6 s and "Copied" is announced. 32 px, 44 px on a
  touch screen. Copy summary and Copy link stay words.

## Stacking and button states

One z-index scale in `app.css` (`--z-raised` 1, `--z-sticky` 2 for the
table heading, `--z-livebar`, `--z-skip`, `--z-toolbar` 12, `--z-legend`,
`--z-popover` 30, `--z-offline`, `--z-side`, `--z-overlay` 40 for the
drawer and the column menu); no stylesheet uses a bare number. Why View
options and Columns opened under the table's heading: the Issues
toolbar (`.filterbox`) is a flex item, so its `z-index: 2` made it a
stacking context level with the sticky heading, which comes later in
the page and won. The toolbar is now `--z-toolbar`, above the heading,
so every popover in it is too. Search tips open leftward from their
button, inside the window. A filled button (View options or Columns
open, a pressed quick view, the current page) stays filled on hover, a
shade lighter (`--text-soft` under `--bg` text): the plain hover's
surface under its light text read 1.1:1.

## Notifications click

`sw.js` resolves the notification's page against the worker's scope
(so a dashboard served under a path keeps its prefix; anything that is
not a path of the dashboard opens the Overview), then brings forward a
kwatch tab already on that page, else the focused or a visible kwatch
tab, which moves there itself (`push.js`, path and query), else opens a
new tab; a tab that can't be focused gets a new one. Every
notification carries its page: an issue its `/issues/<id>`, the test
one `/`, the summary `/issues`. The worker takes over at once
(`skipWaiting`, `clients.claim`; `/sw.js` is `no-cache`), so a fix
reaches browsers on their next visit without subscribing again. The
page's own `new Notification` (no service worker) focuses the window,
moves it and closes the notification on click.

Why a click once did nothing: `main.js` still carried a clean-up from
a release without a worker and unregistered every service worker on
each page load, including the `sw.js` that `push.js` had just
registered. The notification (the test one too, which is shown by the
worker) then stayed on screen with no worker left to handle its
click once the tab closed or reloaded, and the push subscription ended
with the registration. Nothing unregisters the worker now; a worker of
an earlier release at the same scope is replaced by `sw.js`.
`TestBrowserServiceWorkerSurvivesReload` registers the worker, opens
the dashboard again and checks it is still registered, controls the
page and shows a notification with its page. The real click is not
driven in a browser test (a `notificationclick` made by script has no
user activation); the click's logic is checked against fake clients
as above.

## Testing

No page whose content fits the window scrolls or keeps a scrollbar
track (`TestBrowserNoEmptyScroll`, real scrollbars on, every page at
1440x900, 2000x1200 and 390x844). The cause it guards against: the
page shell is `min-height: 100vh` and the live region `#announce`
(`.sr-only`, absolutely placed after it) sat 1px below, so every page
was 1px taller than the window; `.sr-only` now has `margin: -1px`. And
`html { scrollbar-gutter: stable }` (for the drawer) kept an empty
track beside every page that fits; it is gone. Popovers are checked
over the stuck table heading (`TestBrowserPopoversAboveStickyHeading`),
hovered buttons for 4.5:1 text in light, dark and high contrast
(`TestBrowserHoverKeepsContrast`), and the notification click against
the real `sw.js` (`TestBrowserNotificationClickOpensKwatch`), which
must stay registered across page loads
(`TestBrowserServiceWorkerSurvivesReload`).
`TestBrowserShots` saves screenshots of the main pages into `KW_SHOTS`
when set.

Browser tests (`-tags browser`) also run with `KWATCH_BROWSER_TEXT_WIDER=1` (text 2% wider, as Linux draws it) to keep headroom in the phone layout; `KWATCH_BROWSER_WIDE_FONT=1` swaps in Verdana (stricter than the layout promises).

### This round's additions

- **No Issues tabs**: the Active list's tabs (Needs attention,
  Ongoing, Cleanup, All active) are gone; filters do the job. `bucket`
  is an ordinary filter now (`ongoing` or `cleanup`, quick views of the
  same names; `buckets.go` still serves `?bucket=` and
  `facets.bucket`). An old link with `bucket=attention`, `bucket=all`
  or an unknown value opens every active issue and drops it from the
  address.
- **Command boxes** (`KW.cmd`, `KW.cmdCluster` in `js/api.js`) carry the
  cluster line above them; `pages.js` redraws them once the name is
  read. In a list only the first item's line shows (`app.css`).
- **Since your last visit** (`js/ovsince.js`) reads `/api/activity` for
  the smallest window that reaches the previous visit (`visits.js`
  `lastVisit`) and counts the changes after it.
- **Setup checklist** (`js/kwsetup.js`) on the kwatch health page,
  `#setup`. One rule for every item: "✓" done, "!" needs your action
  (a setting not set or failing: no cluster name, heartbeat not set
  up, failing, no channel, Secrets not
  watched, permissions missing), "…" only while something is in
  progress (the first heartbeat ping not out yet, facts not read yet).
  "This cluster has no name" is said there only, not in a notice too.
- **Compression** (`compress.go`): gzip for text bodies of 512 bytes or
  more when the client accepts it; `Vary: Accept-Encoding`; the ETag of
  a gzipped body (and its 304) ends in `-gz`, and `If-None-Match` is
  read without it. `/api/events` passes through.

## Command blocks (`.cmd`, `app.css`)

The kubectl blocks with a copy button are quiet: `--surface` with
`--text` and a `--line` border, so dark mode follows the tokens (no
dark ink block). The answer text above them stays the loudest thing.
`TestBrowserNoFoldsAnywhere` guards that no page holds a `<details>`.

## Plain reveal buttons (`KW.reveal`, `timeline.js`)

What used to be a `<details>` (burst rows in Activity, "Show all
times", "Show what changed", "How to remove it", "Members by group",
"Read it: N, did not: M") is a `button.rv-b` with `aria-expanded` that
shows or hides the next `.rv-body`; Escape closes it and returns the
focus. Only Activity bursts remember their state across redraws; the
others start closed after a redraw (`keepPlace` in `incupdate.js` only
restores `<details>`). No page has a `<details>` left in these files
(`TestBrowserNoFoldsAnywhere`).

## Rules from the 2026-12 review

- "Alerted" and "told" only for a send a channel accepted, proved by
  the send trail or a saved thread reference (proven.go); an announced
  issue with neither is "confirmed", never "not alerted". With no
  channel the words are "Confirmed" (KW.setChannels).
- The releases card lists releases that went wrong and changes with a
  known old and new value; other rows are told on their issue.
- A tab has a number badge only on Timeline.
- The browser alerts prompt shows on the Overview and Settings only.
- Every active row says what is wrong in the server's words.
- kwatch health answers first: verdict, notices, About, the rest.
- On a phone the first answer of an issue is on the first screen.
