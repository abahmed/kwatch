package detection

// Evidence labels that a message writer reads by name. A detector that
// writes one and a writer that reads it share the constant.
const (
	// EvidenceMemoryLimit is the memory limit of a container killed for
	// exceeding it, such as "512Mi".
	EvidenceMemoryLimit = "memory limit"
	// EvidenceMemoryPeak is the highest memory use of the last 24 hours.
	EvidenceMemoryPeak = "memory peak 24h"
	// EvidenceMemoryRise is a steady climb up to the kill, such as
	// "200Mi to 512Mi over 3h".
	EvidenceMemoryRise = "memory rise"
	// EvidenceKilledAfter is how long a run lasted when it was killed
	// soon after starting, written in words: "30 seconds".
	EvidenceKilledAfter = "killed after"
	// EvidenceMemoryJump is a sudden rise in the last readings before
	// the kill, such as "180Mi to 512Mi within 40s".
	EvidenceMemoryJump = "memory jump"
)

// Evidence labels of how a restarting container failed, from facts
// kwatch already holds about its past runs.
const (
	// EvidenceRanFor is how long the last run lasted before it ended,
	// such as "4s".
	EvidenceRanFor = "last run lasted"
	// EvidenceRestartSpan is how long the pod has existed, so that the
	// restart count reads as a rhythm: "2h10m".
	EvidenceRestartSpan = "restarts over"
)

// EvidenceError is the error line a container logged or reported. The
// tracker watches it: the line can arrive after the finding was raised,
// and the incident must then be grouped again by what it says.
const EvidenceError = "error"

// EvidenceExceedsNodes marks a pod whose request is larger than any
// schedulable node's whole capacity: no amount of room would fit it.
const EvidenceExceedsNodes = "exceeds every node"

// EvidenceLargestNode is the whole size of the largest node a pod may
// use, said when the pod asks for more than that.
const EvidenceLargestNode = "largest node"

// EvidencePullError is the kubelet's "Failed to pull image" event of a
// container whose pull keeps failing: it carries the registry's answer.
const EvidencePullError = "pull error"

// EvidenceMissingEnv says an environment variable the container's start
// error names is not declared by its workload's pod template: "STRIPE_KEY
// is not in the env of deployment/checkout".
const EvidenceMissingEnv = "missing env var"

// Evidence labels of a Job that runs far longer than usual.
const (
	// EvidenceRunningFor is how long the Job has run: "2h10m".
	EvidenceRunningFor = "running for"
	// EvidenceRecentRuns is how long the CronJob's recent successful
	// runs took: "8–12m".
	EvidenceRecentRuns = "recent runs"
)

// Evidence labels of a workload scaled to zero while still routed to.
const (
	// EvidenceStillRouted is one way traffic still reaches the
	// workload, written as a clause: "Ingress shop/service-a still routes
	// traffic to it via Service api".
	EvidenceStillRouted = "still routed"
	// EvidenceScaledBy is the field manager that set the replicas to
	// zero, as the API server recorded it.
	EvidenceScaledBy = "scaled by"
	// EvidenceScaledAt is when it did, in RFC 3339.
	EvidenceScaledAt = "scaled at"
)

// EvidenceNeverHealthy is written only for a workload whose first
// rollout has not become healthy yet. Its value is when the workload
// was created, in RFC 3339.
const EvidenceNeverHealthy = "never healthy since"

// EvidenceEditPrefix starts the label of one edit a new revision made to
// its pod template: "edit containers[api].resources.limits.memory". The
// value is "before → after", an empty side written as "unset". At most
// MaxEditEvidence are listed, likeliest culprit first.
const (
	EvidenceEditPrefix = "edit "
	EvidenceEditArrow  = " → "
	MaxEditEvidence    = 3
)

// Evidence labels of a probe that fails while its container is starved
// of CPU.
const (
	// EvidenceCPUThrottled is the share of CPU periods the container was
	// throttled in, such as "72%".
	EvidenceCPUThrottled = "cpu throttled"
	// EvidenceCPULimit is the container's CPU limit, such as "200m".
	EvidenceCPULimit = "cpu limit"
)

// Evidence labels of a container killed by the node running out of
// memory rather than by its own limit.
const (
	// EvidenceKilledByNode is the name of the node that ran out of
	// memory.
	EvidenceKilledByNode = "killed by node"
	// EvidenceMemoryUsed is what the container used before the kill,
	// such as "180Mi".
	EvidenceMemoryUsed = "memory used"
	// EvidenceNodeMemoryUser is one of the biggest memory users on that
	// node, such as "batch/importer 3.1Gi (request 1Gi, no limit)". It
	// repeats, the biggest first.
	EvidenceNodeMemoryUser = "node memory user"
)

// Evidence labels of a container that liveness kills while it is still
// starting.
const (
	// EvidenceLivenessGives is the time liveness allows before the kill,
	// with its parts: "40s (10s delay + 3 × 10s)".
	EvidenceLivenessGives = "liveness gives"
	// EvidenceUsualStart is how long the workload's containers usually
	// take from starting to ready, such as "75s".
	EvidenceUsualStart = "usually ready after"
	// EvidenceStartSamples is how many past starts that figure covers,
	// at most the last five.
	EvidenceStartSamples = "starts seen"
	// EvidenceKilledBeforeReady is "true" when the last run ended
	// within the liveness budget and the container declares a readiness
	// probe: it never reached Ready before the kill. It is written only
	// when no history of starts says how long a start takes.
	EvidenceKilledBeforeReady = "killed before ready"
	// EvidenceLivenessSameCheck is "true" when the liveness probe runs
	// the same check as the readiness probe.
	EvidenceLivenessSameCheck = "liveness same check"
)

// EvidenceExitedOnOwn is the exit code of a container whose last run
// ended on its own with an error, on a probe finding: its probes fail
// because the process is gone, so the probe is a symptom, never the
// lead of the message.
const EvidenceExitedOnOwn = "exited on its own"

// EvidenceLivenessRestarted is the restart count of a container whose
// last run the kubelet is known to have ended for its liveness probe.
// Without it, no text says a failing liveness probe restarts anything.
const EvidenceLivenessRestarted = "restarted for liveness"

// EvidenceProbeResult is how a kubelet probe failed, in a few words
// read from its message: "HTTP 500", "timed out", "connection refused".
// An HTTP status means the application answered: its own check failed.
const EvidenceProbeResult = "probe result"

// EvidenceProbeCheck is what the failing probe asks the container, as
// the spec says it: "http /readyz :8081", "tcp :5432", "grpc :9090" or
// "exec". EvidenceProbeTimeout is its timeout in seconds.
const (
	EvidenceProbeCheck   = "probe check"
	EvidenceProbeTimeout = "probe timeout"
)

// EvidenceProbeLog is the last line naming a failure in the current log
// of a running container whose probe the application answers with an
// HTTP error status: the application's own words on why. It is quoted,
// never interpreted (the crash-log round).
const EvidenceProbeLog = "probe log"

// EvidenceWebhookIntercepts lists the resources ("pods, services") a
// fail-closed webhook with a dead backend intercepts that have objects
// now: their creates and updates are refused.
const EvidenceWebhookIntercepts = "intercepts"

// Evidence labels of a burst of errors in a log that Kubernetes sees as
// healthy.
const (
	// EvidenceLogLine is the most frequent error line, as first seen.
	EvidenceLogLine = "log line"
	// EvidenceSharedService, EvidenceSharedPeer and EvidenceSharedSelector
	// name the Service that sends a new workload requests, the workload
	// that already served it and the labels both carry.
	EvidenceSharedService  = "shared service"
	EvidenceSharedPeer     = "shared with"
	EvidenceSharedSelector = "service selector"
	// EvidenceLogLineCount is how many times that line came up.
	EvidenceLogLineCount = "log line count"
	// EvidenceLogLineBefore is how often it came up in the baseline.
	EvidenceLogLineBefore = "log line before"
	// EvidenceLogBaselineSpan is how long the baseline is, in seconds.
	EvidenceLogBaselineSpan = "log baseline seconds"
	// EvidenceLogErrors is the error lines in the window.
	EvidenceLogErrors = "log errors"
	// EvidenceLogWindow is the window, in seconds.
	EvidenceLogWindow = "log window seconds"
)

// Evidence labels of a node whose tasks stall on a resource: the
// share of the last minute they waited (pressure stall information)
// and the resource ("CPU", "memory", "disk IO").
const (
	EvidenceStalled   = "stalled"
	EvidenceStalledOn = "stalled on"
)
