package detectors

import "github.com/abahmed/kwatch/internal/detection"

// keptSinceKey, with a finding's reason, names the start the finding
// keeps (detection.Context.KeptSince). One reason is one finding of an
// entity, as in the tracker.
const keptSinceKey = detection.KeptStartPrefix

// keptSince is f with the start it was first raised with. A finding read
// from a Warning event begins at the event's latest sighting: while it
// stays raised the tracker keeps its first start, but a restart lists
// the event again with its last sighting, and the failure would begin
// at the restart. The kept start is saved with the detection clocks.
func keptSince(ctx detection.Context, f detection.Finding) detection.Finding {
	f.Since = ctx.KeptSince(keptSinceKey+f.Reason, f.Since)
	return f
}
