# The timings

Part of [The life of an incident](../incident-lifecycle.md).

All durations live in `internal/incident/timings.go` (and, for the pipeline,
`internal/pipeline/announce/timings.go` and `internal/pipeline/coverage/watch.go`);
read the header there for how they relate.

| Name | Value | Why |
| --- | --- | --- |
| `DefaultSettle` / `DefaultPageSettle` | 75s / 15s | one message per failure; pages are urgent |
| `DefaultReviseSettle` | 30s | what follows a new cause arrives together |
| `BurstIncidents` | 3 | this many announceable incidents settling together wait the full settle |
| `DefaultHold` / `DefaultMaxHold` | 3m / 30m | healthy long enough to trust; cap of the doubling |
| `StillBrokenMax` | 2h | the extra hold of a workload still short of replicas ends here |
| `DefaultHeldMax` | 6h | longest a resolve waits for sight of an object kwatch cannot observe; then it resolves as unconfirmed and is not rechecked |
| `DefaultFlapWindow`, `DefaultFlapCycles` | 30m, 3 | how far back recoveries count as flaps; how many make a flapper |
| `ChronicWindow`, `ChronicOccurrences`, `ChronicFactor` | 1h, 2, x4 | a fast flapper must not say "healthy" and "failing" in turn |
| `RepageWindow` | 2h | the same outage must not page twice |
| `recurringHold` | 2 x `MaxHold`, at most `ReopenWindow` (1h) | a recurring incident resolves after this much health; its returns inside it are told as quiet thread updates |
| `ReopenWindow` | 1h | a quick return reopens the incident; a later outage is a new incident linked to it |
| `PageRemindAfter` | 6h | a long outage does not go quiet |
| `RemindEvery` / `ChronicRemindEvery` | 7d / 24h, then 3d, 7d | still-open reminders; ones with no message of their own back off |
| `UnchangedFor` | 30d | a problem unchanged this long is reminded at most this often |
| `PageUnchangedFor` | 7d | a page with no news this long is lowered to Needs attention at its next reminder; a new or worse failure pages again |
| `MaterialGap` | 10m | at most one material update per 10 minutes |
| `CauseHold` | 30s | a cause new to the incident is news once it holds this long |
| `FixWatch` | 10m | when to compare how it fails now with before a fix attempt |
| `RecentWindow` | 30m | how far back "what changed" looks |
| `DigestReportEvery` | 24h | at least one digest a day lists a periodic recurrence |
| `DefaultRemember` | 7d | resolved incidents are kept this long ("3rd time this week") |
| `KnownAfter`, `RhythmWindow` | 24h | a problem heard for a day waits for the digest |
| `routineWindow`, `recurrenceWeek` | 45m, 7d | same time of day counts as a routine (the days past one daylight saving move count an hour off, `clockMove`; only days it went away on its own: a day someone fixed it, by a rollback or a change, does not count, and a routine a page rule names still notifies); window of "the third time this week" |
| pipeline `restoreSettle`, `restoreGrace` | 2m, 10m | restored incidents wait for their findings until the model is rebuilt: the sync plus the settle, their kinds synced; at most the grace |
| announce `StartupWindow` | 2m | cold-start announcements are collected into one summary |
| announce `outageHoldMax` (`announce/timings.go`) | 30s | a namespace outage waits this long for its siblings |
| announce `outageWindow` | 10m | incidents opened this close are one outage; a later failure of the namespace within it, or while a member of that outage is live or its page open, joins that outage |
| announce `outageIncidents` / `outageMinShare` | 5 / 3 | incidents that make an outage alone / when at least half the namespace |
| coverage `Every` / `After` / `Retry` | 5m / 15m / 30m | coverage check cadence, wait before a workload is believed lost, quiet time after a hand-back |
| explain `SignatureWindow` / `SignatureMinWorkloads` / `SignatureKeepWorkloads` | 30m / 3 / 2 | failures sharing one error began this close; this many workloads name the error; this many keep an error an open incident already names |
| `kube.BootWindow` | 10m | a node pool still booting is not an incident; `coverage.After` is longer |
| `kube.WakeQuiet` / `WakeMax` | 10m / 30m | a wake-up ends this long after its last start, or at most this long after its first |
| `kube.ScaleDownSpan` | 15m | workloads set to 0 this close together are one planned scale-down |
| `kube.LeftBehindGrace` | 15m | a routed workload a planned scale-down set to 0 and the following wake-up left at 0 is told this long after that wake-up was over |
| incident `PlannedRuns` / `PlannedMinDays` / `PlannedDays` / `PlannedTolerance` | 3 / 2 / 7 / 30m | a mass scale-down or scale-up with at least `PlannedMinDays` of its previous `PlannedRuns` runs (the same kind begun at the same time of day, ± the tolerance, on an earlier day; days without one are skipped; the days past one daylight saving move count an hour off, `clockMove`) at most `PlannedDays` days old is a scheduled operation |
| incident `PlannedGrace` | 15m | what a scheduled scale-down explains stays held until this long after the scale-up that followed it was over (24h when none does) |
| announce `OngoingEvery` | 6h | an open digest problem that came back and changed since it was listed in full is listed again after this long, even when no other digest is due; an unchanged one waits a day (`DigestReportEvery`) |

---

Previous: [Reopen and supersede](./reopen.md) | Next: [Examples](./examples.md)
