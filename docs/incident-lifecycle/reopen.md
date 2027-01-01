# Reopen and supersede

Part of [The life of an incident](../incident-lifecycle.md).

A resolved incident is reopened as the same incident (same ID, same
Slack thread) when all of these hold (`reopenable` in `reopen.go`):

- people were told: a message of its own reached someone (`Incident.CanReopen`
  reads the delivery record `sentMark.told`, not the settle time). An
  announcement that was held and dropped (resolved inside a startup summary,
  outage hold or digest window) or dropped as out of scope was never heard;
- its tier was at least `Notify`, or it is a held page (`Delivery.pageHeld`),
  or it is a digest-tier incident that a digest listed;
- it was not superseded (see below for a superseded one);
- it resolved within `ReopenWindow` (1h): a quick return is the outage
  flapping, a later one is a new outage;
- the new finding's mode matches. `modes.go` keeps the set of every mode the
  incident's members ever had, and the finding must match one of them. A
  finding or incident with no mode matches any.

On reopen the tier becomes `Notify` (a digest-tier incident stays at the
digest) and a page is marked `pageHeld` (`HoldAtNotify`), so the
incident does not page again. A digest incident's `failing again` update is
not sent on its own: the next digest lists it as recurring (and drops the
resolve line it may still hold for it). It keeps the page's reminders. One `failing
again` update is sent after `ReviseSettle`, so the members that return are in
the same message. If the reopened incident recovers before that update is
due, the update is sent when the failure returns and the incident is `Open`
again (never while `Recovering`). If it recovers for good before that
update was ever sent, it closes without a second resolve message
(`closeUnheardReopen`): the thread already ends on the first resolve.
The same holds when its failure moves to another announced incident
before that update was sent (`quietSupersede`): it closes quietly, with
no "moved" resolve after the resolve.
A superseded incident has its own way back (`reclaim.go`). Its
failures were closed into another incident ("Moved"), so they never
stopped. When such a failure leaves that incident while still failing
and comes back to its own root, the old incident opens again under the
same ID, thread and alert key. This happens, for example, after the
other incident ended or its cause no longer explains the failure. It
counts no return and no flap cycle, and it sends one `failing again`
update that says it is still failing and no longer part of the other
incident. "Still failing" means the failure left the other incident at
that very moment. After a restart it means it was saved failing there
and is back during the restore grace. A failure that recovered in
between comes back by the rules above. The "Moved" resolve keeps its
chat thread or issue for `MovedReopenWindow` (a week, as long as
resolved incidents are kept by default), and the old incident reopens
only within that time.
A failure at a root the incident left when its cause was revised finds
it too (`past_roots.go`). A recurrence carries the roots of the
incident it replaced, so its history is still found from them, but it
never failed there: a failure at one of those inherited roots is a new
incident linked to it, never its "failing again".
After the window, or for another mode, the failure is a new
incident that remembers the old one (linked as its `previous`); within
`RepageWindow` (2h) of a page it still notifies instead of paging again. A reopen also forgets the fix attempt
of the earlier occurrence (`Attempt`, the unsent attempt and its late flag).
It keeps the cause of the earlier occurrence, and the first solve of the
return judges it again (`judgeCarried` in `cause_carried.go`). A cause
that blames a change made before the window the change rules count for
the new onset (`explain.DefaultWindow`, or `explain.ExposureWindow` for a
ConfigMap or Secret) gives way to what that solve found, unless the solve
blames the same change again. The timeline says "cause dropped: the
change it blamed is too old for this return". A silent blip that is
revived is judged the same way; a return inside the resolve hold is the
same occurrence and keeps its cause. The dashboard never says an
incident started after a change or release too old for its onset
(`incident.ChangeTooOld`).
What an incident remembers of the earlier ones is bounded: the 30 most
recent resolved occurrences with how each ended (`History`, `HistoryKept`)
and the 30 most recent open times (`Occurrences`), which routines and
rhythms read. The weekly count of the "happened again (3rd time this
week, last time Mon 14:02 UTC)" note is `Incident.TimesThisWeek`: the
occurrences in `History` people were told of (announced or paged) in the
last week, this one included, and never below `RepeatCount`. Every
message that says "Nth time this week" reads the same count, so the
timeline and the thread never give two numbers for one return. A blip
nobody heard of, or an opening whose failures moved to another incident,
is no time of its own; with no earlier time told the note gives no count
("happened again (last time Mon 14:02 UTC)"). `RepeatCount`, the "Nth
time in 2h" count, counts every return of the run, told or silent: a
return inside the resolve hold that says nothing (`heldReturn`) is still a
time, so the next told return gives the true number. The dashboard's "failed
again N times" is another count on purpose: every opening kept, silent
returns included, with no week. The note names when the last time was,
never the ID of the incident the recurrence replaces and forgets.

Keeps coming back (`recurring.go`). A failure that returns every 40
minutes is too slow to flap (`FlapWindow`) and too regular to be news, yet
each return said "failing again" and each recovery "healthy again". The
third told return of a notification inside one run of returns (`RepeatCount`
reaches `FlapCycles`, 3, each return within `RepageWindow` of the last
resolve) is the last that speaks on its own. It is decided when that return
is told, with its members back, and does three things:

- One update says "keeps coming back: 3rd time in 2h" and that kwatch posts
  news in this thread and lists it in the digest
  (`Decision.KeepsComingBack`, sent once: `Delivery.recurringSaid` is
  saved).
- The incident falls to the digest tier and is marked demoted, like one that
  only waits for the digest (`reassess`). Each later return is still told,
  quietly: a short update in the same thread, "failing again: 4th time in
  2h" (`Decision.RecurringReturn`, `threadNews`), at the digest tier. It is
  never a new root message, a page or a mention. The digest lists the
  incident among its ongoing problems, as "keeps coming back: 4 times in
  2h" (a digest is not sent for it alone: it goes out with the next
  digest, or once a day while it keeps coming back unchanged). A return that
  comes inside the hold, before the incident resolved, is told the same
  way (`recurringReturn`). Its resolve and a new cause go to its thread
  as well.
- It resolves only after twice `MaxHold`, at most `ReopenWindow`, of health
  (`recurringHold`), the longest a return still counts as the same outage.
  A quick flapper (`Flapping`) keeps its own single "flapping" update: its
  returns are not told one by one. Each return after a recovery is still
  a cycle (`Cycles`; not the quiet of a crash loop), so a flap that goes
  on for hours is never "steady: failing without a break" and never
  turns open to flap again with a second update.

Which providers hear a recurring return: every one that heard the
incident, as for any update, at the digest tier (marker, status `info`,
route severity `info`). A chat with threads (Slack with a bot token)
replies in the incident's thread. A provider without threads (a webhook,
a plain chat channel) gets one more short message of the same
conversation. Email threads it by header. A paging tool or an issue
tracker updates the alert or issue it keeps by key with the lowered
severity: the message is not a page (no `RaisesPage`, no page key) and a
pager that keys on the incident does not open a new alert or ring again.
Routes still apply: the namespace, owner and severity of a route match as
for any update, and a provider that heard the opening keeps hearing the
follow-ups. Browser alerts follow the issue level of the dashboard: a
recurring incident is at the `digest` level, so only a browser set to tell
Low issues hears the return.

It reads returns that happened; it predicts nothing. It is not applied to:
a held page (it is already held at notify and pages at most once more, see
the flapper below), an incident whose tier a severity override fixes, one
already at the digest tier, or a cluster set to no flapping
(`NoFlapping`). It ends the moment the failure is not the one that came
back: a current mode that no earlier occurrence had, or a failure worse than
a notification (a page rule, lost traffic), makes `tierWhy` give the normal
tier again and the incident rises as any does.

How paging state works now:

- `Delivery.OpenAtPagers()` (`MarkPaged` / `ClosePage`) means the alert is
  open at the paging and issue-tracker providers. Any message of the
  incident's own that is not a resolve (an announcement or an update,
  `scopePaging` in `pipeline/deliver.go`) sets it. The exception is every
  message of an incident held at notify (`Delivery.pageHeld` with a tier
  below page, `pageHeldBack`): the `failing again` update of a reopened
  page, its reminders and its material changes go to chat only
  (`SkipPaging`) and do not set it. The original page is the one page of
  that outage; its resolve closed the alert, and `Paged` stays false after
  it. The held incident reaches the pagers again in two ways only: its tier
  is page again (the hold ends, see below), or it is a flapper (next
  item). Nothing else it says, however long the outage lasts, opens an
  alert.
- A flapper is the exception to the exception (`pagesFlapper`,
  `flap_page.go`). When a held page becomes `Flapping`, or comes back for
  the third time in a run of returns (`RepeatCount` at `FlapCycles`), the
  `flapping` or `failing again` update of that moment goes to the pagers
  once per incident, at the page tier: its decision carries `Tier` page,
  though the incident itself stays held at notify. The timeline notes
  `paged: keeps coming back` and the log says `incident paged: keeps
  coming back`, as the tier does not change. That reopens the alert,
  so an outage that keeps coming back is not left with no open alert at the
  pagers after the first resolve closed it. With the alert open nothing
  more is sent to the pagers, and the hold is not released into a second
  page (`holdsPage`); the resolve of a stable recovery (`MaxHold` of
  quiet) closes the alert like any other. It is once per incident for good:
  `flapPaged` is saved with the incident, so a restart does not allow a
  second one. An incident someone acknowledged (the thread was told, or the
  annotation is on the root or a member), paging that is switched off, and
  a held page that is half of an outage another live incident already paged
  for (`pagedBeside`, the same test the hold's release uses) never page
  here: they would open a second alert beside the one that is open.
- A held repeat that keeps failing is not a flap. When it has failed
  without a recovery for `PageSettle` plus the base `Hold` since its last
  return (the settle and the hold a first recovery waits, not the doubled
  holds of a flapper; a flapping incident counts too), and
  nobody acknowledged it, the hold ends (`releaseHeldPage`) and the next
  update pages once. It does not while another live page of the same
  story, or one announced with it, is open, nor when the alert is already
  open at the pagers. A flap that recovers again inside the hold never
  pages. A severity override (`severityByReason`, owner kind) raises the
  severity of a repeat but never undoes the hold (`overrides.apply`).
- A roll-up of several pages pages once per namespace: the first page-tier
  member of a namespace pages and the others are held at notify like a
  repeat, with the same release. The hold is not news: the roll-up told
  the problem, so the held incident sends no "material change" for the tier
  it lost (`HoldPage` adopts the fingerprint). A namespace outage message
  holds the page-tier members it did not page for in the same way, so their
  reminders do not page for an alert nobody opened. Nodes, zones and pools
  that fail in one settle window share one incident (`Incident.Merged`),
  and a node outage that settles beside one that already paged is held the
  same way.
- A node outage that spreads slowly names itself twice, by the node first
  and, minutes later, by the zone or pool that now fails as a whole. The
  announced incident of a node of that place takes the place as its root
  (`retakeZone`, `attach_zone.go`) instead of a second incident being
  announced beside it: one thread, one alert, one revised cause. The nodes
  it merged that the place covers leave `Merged`, and a finding placed at
  the node it left stays with the moved incident (`ofStoryAt`).
- A paged node outage whose failures split over outages of the nodes
  themselves is not closed as healthy, because they are still failing. It is
  closed as moved into the first of those that was announced
  (`splitOutage`, `attach_revise.go`). While they are all still settling it
  waits, since a settling outage may never send a message for the "Moved"
  close to point at. If none is ever announced, it recovers and resolves on
  its own.
- A page held in the startup summary or an outage hold is paged on its own
  when it is announced. If it was held at notify and its update later
  reaches the page tier, the hold pages it then (`risesToPage`) and marks it
  paged, so the page is not lost; an outage hold pages the namespace once.
  A listing (roll-up, outage message) never pages an incident whose alert is
  already open (`pagedAlready`).
- A quiet supersede (a resolve without a message) purges what is still held
  for that incident: the announcer's hold, the startup summary, the digest
  and the outage hold (`TakeQuietResolves` returns the IDs). A held
  announcement is never sent for an incident that was resolved quietly.
- The route of the incident (`Incident.AnnouncedRoute`: namespaces,
  finding reasons, severity) is recorded when the incident is announced and
  widened by every update that is sent (union of namespaces and reasons,
  highest severity), and persisted. Delivery routes the resolve with it
  whole after the members are gone, so a pager route that only a later
  update matched still hears the resolve, also after a restart.
- A restored held page whose alert is open at the pagers (`Paged`) is
  announced again to chat only (`Decision.PagedAlready`) and stays paged.
- A new incident on a root and mode whose alert key a live, revised incident
  still holds gets a numbered key suffix (`freeAlertKey`), so the two never
  update or resolve each other's alert.
- A resolve closes it, and the resolve goes to the pagers only when `OpenAtPagers()`
  was set. A resolve for an alert nobody opened is not sent to them.
- A page to a pager that is down is not redirected to chat. Chat already
  gets its own copy of the message, and a chat fallback cannot open or close
  an alert by key, so the pager keeps retrying the opening and the resolve
  until it takes them (`mustReachPrimary` in `delivery/delivery.go`). If the
  pager stays down, nobody is paged; the health of the provider says so.
- In a full provider queue a resolve takes the place of the newest routine
  job, never of another resolve or of a page announcement. A resolve that is
  dead-lettered, expires or is dropped is logged at error with its alert key
  and counted in `kwatch_delivery_resolves_lost_total`: its alert may stay
  open. A resolve sent to an issue tracker that has no issue mapped for the
  key logs a warning with the key.
- Delivery marks an incident paged when the message is handed over; if every
  pager then gives up on its messages for good, delivery tells the pipeline
  (`PageObserver`) and the flag is cleared, so a later resolve is not sent
  to a pager that never held the alert. A job still queued or retrying keeps
  the flag.
- A record restored from an older version that was announced counts as paged,
  because sending a resolve is the safe mistake.
- `isPage` (page tier or `pageHeld`) and `reachedPaging` (`isPage` or
  `OpenAtPagers()`) in `flags.go` keep a page's resolve from being dropped or demoted.

Slack and the reopen thread. A resolve of an incident that may reopen
(`Incident.CanReopen`: announced, notify tier or held page, not superseded)
carries `Message.ReopenWithin` (`ReopenWindow`). The Slack provider keeps
the conversation after that resolve until the window has passed, instead of
forgetting it. A `failing again` update inside the window is a reply in the
old thread, and the root message is edited back from the resolved marker to
the failing one; the next resolve edits it to resolved again. After the
window the conversation is dropped (a later failure is a new incident with
a new root), and the kept thread, with its end time, is saved with the other
threads, so a restart does not break it. The kept threads count toward the
same size bound as the open ones. A resolve that cannot reopen, or a
roll-up member's, is forgotten at once.

On restore, an announced incident that was `Flapping` is kept like an open or
recovering one (`openAnnounced` in `pipeline/restore.go`).

When a cause revision moves every member of an announced incident to another
announced incident, the old one is resolved as `superseded`. Its timeline
names where the failures went, once (`supersede`, `supersede.go`), and a
supersede that is cancelled (a failure came back to it, or the incident it
moved to ended first) is noted as `move cancelled: ...`; both are logged. If its failures
are the same ones people were just told about and it never paged, that
resolve is not sent. Otherwise its "Moved" close waits until the incident
that took over has sent its own `cause revised` update (`takeoverDue`,
`supersede_wait.go`): the thread that says "Moved" points at a message that
exists. A roll-up member that never spoke on its own has no chat thread, so
its close goes to the pagers only; one that did speak gets the close in chat
too (`SpokeOnItsOwn`). A listing is over when every incident it named is
resolved and so is every incident that took over its failures, or the
recurrence of a forgotten one (`Manager.Closed`, bounded walk).

When the last failures of an announced incident leave it for causes of
their own while they still fail, at more than one place or at a place its
story does not move to, and none of its failures recovered since people
last heard of it, the incident splits (`moveEmpty`, `apart.go`). Its
timeline says "its failures went their own ways; this ends here", and after
the usual hold it resolves as `its failures now have their own causes`
(`ReasonApart`): "⚪ Split: the failures of this incident now have their
own causes and are not resolved. They are now part of the incidents of
service-a, service-b and service-c in shop." It names only the incidents
that still hold a failure, and wears the stopped marker: its alert closes,
but nothing was fixed. It is no recovery: it never says "healthy again", no
fix is confirmed after it, and the dashboard does not mark its objects as
recovered. Like a superseded close, it is no resolve in the dashboard's
activity, insights and trends, and the weekly summary leaves it out: the
incidents its failures went to count them. It takes the place of the
recovery message, so it adds none. Where its failures went is saved with
the incident (`Moved.Apart`), so a restart during the hold still closes
it as a split.
Like a superseded close, a roll-up member that never spoke on its own
closes for the pagers only. When some of its failures recovered (its node
is no longer under pressure, most of its pods run again), it ends as a
recovery, as before. A failure that comes back to
it during the hold cancels the split, and when its failures recovered
before the hold ended, it resolves as a recovery. When its failures come
back to it after the close, it is "failing again", never "after it
recovered" (`Occurrence.Split`).

An incident that is moved to a cause that is not a page keeps the page tier
(a page is never un-paged). The update says what became of the cause it
replaced when that recovered: "Node n1 has recovered; cart in shop still has
two open failures." (`Incident.FormerRoot`, `formerRootSentences`).

A cause that only ties with the root of an announced incident does not move
it. Once the incident is older than `explain.TemporalExclusion`, a new cause
whose rival is the incident's root, or one that an alternative of the same
row explains at least as well, is a re-rank, not news: the finding stays
(`edgesOutIncumbent`).

---

## What the next first message remembers

A failure people were told of in the last 30 days says so in one line of its
next first message (`Recurrence.Sentence` in `recurrence.go`): "Seen once in
the last 30 days, on 12 Dec, with the same error. Last recovered after a
change by alice (2d ago); bob undid it at 14:05 UTC."

- **The same error** (`past_error.go`) is said only when a container left the
  same normalised error both times. Errors are kept as hashes.
- **Undone** (`fix_undone.go`) is said only when a later rollout of the same
  workload set every field back to the value the earlier change replaced.
  kwatch keeps no values of a ConfigMap or a Secret, so an edit of one is
  never called undone.
- It names what the recovery came after, not what cured it.

Previous: [Recovering and the resolve hold](./resolve.md) | Next: [The timings](./timings.md)
