package detection

// KeptStartPrefix is the prefix that, with a finding's reason, names the
// start a raised finding keeps (Context.KeptSince). One reason is one
// finding of an entity, as in the tracker.
const KeptStartPrefix = "since/"

// keepStarts keeps with the onsets the start each failing finding of
// one evaluation was first raised with, as the tracker keeps it while
// the finding stays raised. The onsets are saved and restored, so the
// first look after a restart gives a finding read from data dated
// later (the last kill of a container, the last sighting of an event)
// the start it had, not its latest sign. Other looks leave the start
// to the tracker. A configuration risk keeps no start: it stands for
// good, and there are many of them, so they would crowd the failures
// out of the budget (MaxKeptStarts).
func keepStarts(ctx Context, found []Finding) {
	for i, f := range found {
		if f.Advisory {
			continue
		}
		key := KeptStartPrefix + f.Reason
		restored := ctx.onsets.restoredStart(key)
		ctx.onsets.running(f.Detector)
		if since := ctx.KeptSince(key, f.Since); restored {
			found[i].Since = since
		}
	}
}
