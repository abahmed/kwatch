# What happens to alerts when kwatch restarts

kwatch runs one replica (`replicas: 1`) unless you add
[standby replicas](./production-operations.md#standby-replicas). When that pod restarts, for an
upgrade, a config change, a drain or a crash, kwatch is not watching until
the new pod is ready. This page says what you can rely on and what you
cannot. The mechanics of the gap are in
[Production operations](./production-operations.md).

## What you can rely on

- **Alerts that were queued are kept.** Every alert is written to the state
  file on the volume (the outbox) when a provider queue accepts it, and
  removed when the provider, or its fallback, accepted it. A planned stop
  flushes the outbox first; the next pod sends what is left, oldest first,
  before any new alert.
- **Open issues are kept.** Issues, their timelines and the thread ids of
  your chat messages are saved, so an issue that was announced before the
  restart is not announced a second time, and its later updates go to the
  same thread.
- **A restart is quiet unless there is news.** It sends at most one
  message: the gap after a long downtime, what changed meanwhile, and the
  open issues that are new or got worse; the ones already told and
  unchanged are only counted. A short restart with nothing new sends
  nothing (the health page and audit log still record it).
- **Nothing is sent twice by two pods.** Only the pod that holds the lock
  claims the state file; an old pod that lost it stops sending.
- **An API server outage does not restart the pod.** While the API server
  is down kwatch cannot renew its lock, so it stops sending, then rejoins
  the election in the same process and leads again once the API server is
  back. A lock lost while the new session is still starting, or an outage
  that hits the session's own startup calls, rejoins the same way, waiting
  longer (1 to 30 seconds) after each start that fails in a row. kwatch
  exits, and Kubernetes restarts it, when it cannot prove the old session
  stopped sending and writing, and when a step fails in a way waiting
  cannot fix (an invalid configuration, a missing permission, a broken
  state volume).
- **A restart is never silent about a failure.** After the restart kwatch
  lists the cluster again. An issue that is still happening is found again
  and keeps its place; a short grace after the restart keeps it from being
  closed just because its evidence has not been read yet.
- **A short restart does not reset waiting periods.** kwatch saves when
  each bad state began (the waits its checks count, and the time each
  watched value took its current value) with the state file. After a
  restart of five minutes or less, a value that is the same as before
  keeps its start, so a problem that was about to be reported is
  reported on time, not a full wait later. A value that changed while
  kwatch was down, or a longer downtime, starts the wait again.
- **Kept crash logs survive a restart.** The last lines of a failed run
  are kept for 24 hours as evidence. They are saved with the state file,
  so an issue about a pod that was deleted before the restart (a failed
  Job, a replaced crashing pod) still shows its log afterwards. The
  kubelet cannot serve that log again.

## What is not guaranteed

- **Nothing is watched during the gap.** A failure that starts and ends
  while kwatch is down is not reported. One that starts in the gap is
  reported once kwatch is ready and has listed the cluster.
- **At least once, not exactly once.** If the pod dies after a provider
  accepted a message and before the outbox record was removed, that
  message is sent again after the restart.
- **A hard crash can lose the last moments.** The outbox is written by a
  background writer in small batches. A crash (not a planned stop) can lose
  alerts queued in the last moments before it.
- **The outbox has limits.** It holds at most 2048 messages and drops ones
  older than 24 hours; a drop is counted in the metrics, not silent.
- **Messages that were already dead-lettered stay gone.** A message that
  every provider refused for good is not retried after a restart.

If you need a signal while kwatch itself is down, use the heartbeat
(`config.heartbeatMonitor`), which is checked from outside the cluster. Afterwards the dashboard marks the time kwatch was not running on its
charts, in Activity and in issue timelines, so the gap is not read as a
quiet time.
