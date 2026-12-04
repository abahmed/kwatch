package notification

// Status markers. A narrative note starts with exactly one of them and
// carries no other emoji.
const (
	MarkerPage     = "🔴"
	MarkerNotify   = "🟠"
	MarkerLow      = "🟡"
	MarkerResolved = "✅"
	// MarkerStopped opens the end of an incident kwatch stopped watching
	// while it was still not healthy: the alert closes, but nothing was
	// fixed, so it does not wear the resolved marker.
	MarkerStopped = "⚪"
)

// Markers lists every status marker, loudest first.
func Markers() []string {
	return []string{MarkerPage, MarkerNotify, MarkerLow, MarkerResolved,
		MarkerStopped}
}
