# Reminders

Part of [The life of an incident](../incident-lifecycle.md).

Reminders say `still open` when nothing else changed (`reminderEvery` in
`lifecycle_reminders.go`). Each gap below counts from the announcement,
the last reminder or the latest update with news (`Marks.NewsAt`),
whichever came last (`remindFrom`), so a reminder never follows an
update by seconds.

- A page (or a held page) is said again once after `PageRemindAfter` (6h),
  then every `RemindEvery` (a week).
- A page whose failure had no news for `PageUnchangedFor` (7 days, counted
  as for `UnchangedFor` below) is lowered to Needs attention at its next
  reminder, which becomes the one update that says so: "Failing unchanged
  for 7 days: moved from urgent to needs attention. A new or worse failure
  pages again." It reaches the thread and the pagers, adds no message, and
  is reminded weekly from then on (`page_unchanged.go`). What its failure
  looked like then is saved with the record (`Marks.PageEased`), so a
  restart keeps it lowered; a new reason, a wider impact, a new cause or a
  new release raises it back to a page as any rise does. A held page is
  already Needs attention and is left alone.
- When some workloads of the incident recovered and others did not, the
  reminder names both: "Healthy again: api. Still failing: cart."
  (`recovered_parts.go`). A workload counts as recovered when all its
  replicas are ready and no other incident is about it.
- An incident that has no message of its own (digest tier, or one a
  roll-up or summary only named and that never spoke since:
  `hasOwnMessage`) is said again after `ChronicRemindEvery` (a day), then
  3 days later, then a week later, and weekly from then on ("still failing,
  for 3d now"); `chronicBackoff` in `reminder_backoff.go`. Once a message
  of its own reached chat (that first reminder, an introduction, an
  update), it is reminded like any other. News (a rise, a new cause, new
  objects, a reopening) starts the gaps over at a day; a reminder, an
  introduction and a lowered page tier are not news and keep them. The
  count is saved with the incident, so a restart keeps the back-off.
  Without a reminder nobody would hear of it twice, but a low problem that
  changes nothing does not need one every day.
- Every other tier is said again every `RemindEvery`.
- A problem unchanged for `UnchangedFor` (30 days) is said again at most
  every `UnchangedFor`, whatever its tier (`unchangedGap`). Unchanged is
  counted from its latest news (`Marks.NewsAt`, saved with the record),
  or, without news since, from when its failure began: a deletion stuck
  for a year that kwatch first saw today is reminded monthly from the
  start.
- Nothing is reminded inside the restore grace after a start
  (`bootQuiet`): the restart says what is news, and a reminder that fell
  due while kwatch was down goes out when the grace is over.

A flapping incident also gets its reminder when it is due.

## Notifications still failing

A notification that stays failing (a crash loop at startup nobody fixed)
is told once and reminded only a week later: the days between were
silent. Now the digest lists each such incident as one line a day, in
its reminder wording: `mailer in shop keeps crashing; still failing, for
three days now` (`announce/ongoing_failing.go`). It is listed when it is
open and failing, a notification (a page has its own reminders), not
acknowledged, announced to people (not out of scope), told nothing for
`FailingAfter` (a day, counted from its announcement or its latest
reminder), still wanted by the scope (a silence or a maintenance window
quiets it), and reminders are on. A failure that keeps coming back
inside its hold has its own daily count (see
[resolve](resolve.md)) and is not listed; nor is one told on each return
in its thread. The line sits with the ongoing problems, capped with them
(`+N more still failing`), at most once in `FailingAfter` (24 hours)
per incident, and routes at info: it never interrupts.

It rides along a digest that goes out anyway. When no digest is pending
as one falls due, it opens the digest window itself, at most once in 24
hours (`noteFailing`): a quiet cluster still hears of it. The window
opens at the moment the line falls due, and the loop wakes for it
(`NextFailing`), so how often kwatch happens to run changes nothing. One that falls due within those 24 hours waits for a digest
that goes out anyway, or for them to pass. Both limits are rolling
intervals, not calendar days, so what is said depends only on how long
ago things happened. When each line was listed and when a window last
opened for them are saved with the digest state (`DigestState.Failing`,
`FailingWoke`), so a restart says nothing twice.

## Ongoing digest problems

A digest lists a problem once, and the reminder above comes only
when the incident stays quiet. A digest-tier incident that a digest listed
and that is still failing and not acknowledged (open, or flapping with a
failure right now; one that recovers, or flaps and is healthy at the
moment, is left out, because "still failing" would be false:
`stillFailing` in `announce/ongoing.go`)
is therefore named again in the digests that go out, as an ongoing item
in the Problems list: `Service service-a (shop) is still failing, for two days
now.` Each ongoing item is listed in full at most once a day (UTC): in the
first digest of the day, or when it changed (flapping, its reason, how many
things fail, its cause). A problem that began more than `WeeklyAfter` (7
days) ago and did not change is listed in full at most once a week (ISO
week, UTC): the first digest of the week lists it with the others still
open. Other digests carry one line for the rest: `3 more
still failing, unchanged (service-a, db, cache +1)`. The audit entry of a digest
names every ongoing item. The list is capped like the rest (five, then
`+N more still failing`; `announce/ongoing_compact.go`).

An idle webhook (a fail-closed webhook whose backend is gone and that
refused nothing) is announced once, falls to the digest quietly and is not
reminded: its daily "still failing" is the digest line.
An ongoing problem that came back since its last listing also opens a
digest window on its own, so a quiet cluster still hears about a problem
that never goes away (`announce/ongoing.go`). One that is the same as a
digest last listed it in full waits a day after its last listing
(`DigestReportEvery`, `ongoingDue`): a failure that keeps coming back
unchanged costs one digest of its own a day, as a return listed lately does
below, and that digest would only count it as unchanged. One that changed
since (it flaps now, fails for another reason or in more places, or has
another cause) waits `OngoingEvery` (6h). A worse stage or a page leaves the
digest tier and is told at once.

A digest-tier failure that a digest listed within the last day and that
comes back (`incident.DigestWorthy`) opens no digest window of its own: its
return joins the pending digest and goes out with one that is sent anyway,
and its recovery is left out. Once a day has passed since it was last
listed, its pending entry opens the window itself, so a failure back every
couple of hours costs one digest a day, not one per return. The line reads
`api in shop keeps coming back: 12 times in one day`
(`announce/digest_returns.go`).

## Acknowledged incidents

A person acknowledges an incident by annotating its root, or one of its
members, with `kwatch.dev/ack` (see `ack.go`):

```text
kubectl annotate deploy/api kwatch.dev/ack="looking into it"
```

- While the annotation is there, `reminderDue` is false, so the incident
  neither reminds nor wakes the tick for a reminder. That covers the page
  reminder too: the page already happened. Everything that is news still
  goes out: a worse state, a changed cause, the resolve.
- `ackStep` (step 4 of `openSteps`, and `flappingNews`) tells the thread
  once, `Acknowledged on deployment/api: "looking into it"`, and, when the
  annotation is removed, once, `Acknowledgement removed`. Reminders then
  count from the removal. It waits while a material change is not yet
  told, so it never swallows news. kwatch does not name who set the
  annotation: an object records the tool that wrote it last, not a person.
- Editing the note changes nothing in the thread; only the appearance and
  the removal are told.
- The timeline notes the acknowledgement being set or removed, and the log
  says `incident acknowledged` or `incident acknowledgement removed`,
  whatever the tier: a digest incident's acknowledgement holds its
  reminders back too. Only the message is limited to incidents people are
  messaged about (`noteAck`).
- A reopen inside `ReopenWindow` is the same incident, so the
  acknowledgement still applies and is not told again; its one `failing
  again` update still goes out, because the resolve ended the thread. If
  the annotation was removed meanwhile, the removal is told after it.
  An annotation set while the incident waited to resolve counts too:
  "before the incident opened" means before its first opening
  (`FirstOpened` in the record), not before the reopen. A reclaim and a
  revive move `Opened` as well and keep the first opening the same way.
- A new incident (after the window, or another mode) is not pre-acked by
  the old one. An annotation that was on the object before the incident
  opened is ignored for it (`staleAck` in `ack_stale.go`): no mention in
  the announcement, and it reminds, releases a held page and pages a
  flapper as usual. "Before" is the `Since` of the model's ack attribute,
  when kwatch first saw the annotation with its present note, so changing
  the note, or removing the annotation and setting it again, acknowledges
  the new incident. A restart rebuilds the model and would make every
  annotation look new, so the incident keeps the objects whose annotation
  it ignored (`AckIgnored` in the record), from its first look while it
  still settles, and goes on ignoring them until the annotation changes
  after the restore grace. A recurrence takes them over from the
  incident before it.
- An annotation written while the incident still settles is about it: the
  announcement says `It is already acknowledged (annotation on
  deployment/api)`, no separate update follows, and reminders are held.
- The note is a person's text: kwatch reads it as one line, removes
  credentials, bounds it to 200 bytes and only ever quotes it.
- `Incident.Ack` is persisted, so a restart does not tell it again. While a
  restored incident is inside the restore grace the model is still being
  rebuilt, so a missing annotation is not read as removed.
- For the dashboard the acknowledgement also records `Since`, when kwatch
  saw it appear or its note change, and `By`, the field manager that wrote
  the annotation (`kubectl-annotate`). The informer transform reads it from
  the managed fields before it trims them (the latest manager whose field
  set holds `f:kwatch.dev/ack`) and stamps it on the cached object, and the
  translator turns it into the `ack.by` attribute (`kube.AttrAckBy`,
  `ack_manager.go`). It is an attribute, not a change: an edit of an
  annotation is not a change to the object, and the change history feeds
  the root-cause reasoning, fix attempts and resolves. `By` is empty when
  the managed fields name no writer. Neither is told to the thread, and
  older records restore without them.

---

Previous: [Updates](./updates.md) | Next: [Recovering and the resolve hold](./resolve.md)
