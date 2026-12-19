package scenarios

import (
	"math/rand/v2"
	"time"

	"github.com/abahmed/kwatch/internal/replay"
)

// metaNoiseNamespace is where the noise lives; no scenario uses it.
const metaNoiseNamespace = "unrelated-noise"

// metaNoiseUpdates caps how often the noise pods are reported again.
const metaNoiseUpdates = 40

// relNoise adds a healthy Deployment and pods in a namespace of their
// own, reported again every few minutes for as long as
// the log runs. The pods name no node: a node added to the cluster, or
// a pod on an existing one, is not unrelated to a node or zone outage.
// Nothing in the log is about them.
func relNoise(
	r *rand.Rand, log replay.Log,
) (metaVariant, bool, error) {
	const node = ""
	c := newCluster(log.Start, "")
	w := c.deployment(metaNoiseNamespace, "noise-web",
		"registry.example.com/noise-web:1", 2)
	c.list(w.objects())
	c.list(w.pod(0, node), w.pod(1, node))
	end := log.Start
	if n := len(log.Entries); n > 0 {
		end = log.Entries[n-1].At
	}
	for i := 0; i < metaNoiseUpdates; i++ {
		c.after(time.Duration(30+r.IntN(600)) * time.Second)
		if c.now.After(end) {
			break
		}
		c.update(w.pod(i%2, node))
	}
	merged := merge(log.Start, log, c.log())
	return metaVariant{log: merged, back: metaIdentity}, true, nil
}
