package scenarios

import (
	"bytes"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/replay"
)

// scaleSmall is the shape of the large profiles at a size that replays in
// a moment, so the generator and the planted failures are checked on every
// test run, with -race too.
var scaleSmall = scaleProfile{
	name: "small", nodes: 20, deployments: 60, replicas: 3,
	warningsPerHour: 3000, certRequestsPerHour: 600, nodeClaimsPerHour: 60,
	replacementsPerHour: 600, statsEvery: 10 * time.Minute,
	look: 5 * time.Second, churn: 20 * time.Minute,
}

// The same profile always generates the same log, byte for byte: a
// budget that moves must move because the engine did.
func TestScaleGeneratorIsDeterministic(t *testing.T) {
	encode := func() []byte {
		var out bytes.Buffer
		log := generateScale(scaleSmall, scaleStart).log
		if err := replay.Write(&out, log); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	first, second := encode(), encode()
	if len(first) == 0 || !bytes.Equal(first, second) {
		t.Fatalf("two generations differ (%d and %d bytes)", len(first),
			len(second))
	}
}

// Failures planted at the start and during the churn are all found, and
// the churn around them raises no incident of its own.
func TestScalePlantedFailuresAreFound(t *testing.T) {
	m := runScale(t, scaleSmall)
	if missing := missingPlants(m.gen.plants, m.incidents); len(missing) > 0 {
		t.Errorf("planted failures with no incident: %v (incidents: %v)",
			missing, rootsOf(m.incidents))
	}
	if strays := strayRoots(m.gen.plants, m.incidents); len(strays) > 0 {
		t.Errorf("the churn raised incidents of its own: %v", strays)
	}
	if want := scaleSmall.pods(); m.model.Entities < want {
		t.Errorf("the model holds %d entities for %d pods",
			m.model.Entities, want)
	}
}
