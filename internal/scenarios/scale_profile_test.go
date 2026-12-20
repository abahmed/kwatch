package scenarios

import (
	"os"
	"time"
)

// A scale profile is the size and busyness of a synthetic cluster the
// replay generator builds (scale_gen_test.go). The short profile is a
// tenth of what Kubernetes supports and runs in CI; the large one is the
// upstream maximum and runs only when KWATCH_SCALE_PROFILE=large.
type scaleProfile struct {
	name        string
	nodes       int
	deployments int
	replicas    int
	// Rates are per simulated hour.
	warningsPerHour     int
	certRequestsPerHour int
	nodeClaimsPerHour   int
	replacementsPerHour int
	// statsEvery is how often every pod gets a kubelet usage sample.
	statsEvery time.Duration
	// look is the simulated time one batch of churn spans: one engine
	// look per interval.
	look time.Duration
	// churn is how long the cluster stays busy after the sources sync.
	churn time.Duration
}

// pods is the number of pods the profile lists before the churn.
func (p scaleProfile) pods() int { return p.deployments * p.replicas }

// scaleShort is 500 nodes, 15,000 pods in 3,000 Deployments, 50,000
// Warning events an hour and churning cert-manager CertificateRequests
// and Karpenter NodeClaims: about 10% of the upstream limits.
var scaleShort = scaleProfile{
	name: "short", nodes: 500, deployments: 3000, replicas: 5,
	warningsPerHour: 50000, certRequestsPerHour: 3000,
	nodeClaimsPerHour: 120, replacementsPerHour: 6000,
	statsEvery: 10 * time.Minute, look: 5 * time.Second,
	churn: 20 * time.Minute,
}

// scaleLarge is 5,000 nodes and 150,000 pods, the documented upstream
// maximum, with every rate ten times the short profile's.
var scaleLarge = scaleProfile{
	name: "large", nodes: 5000, deployments: 30000, replicas: 5,
	warningsPerHour: 500000, certRequestsPerHour: 30000,
	nodeClaimsPerHour: 1200, replacementsPerHour: 60000,
	statsEvery: 10 * time.Minute, look: 5 * time.Second,
	churn: 10 * time.Minute,
}

// scaleProfileEnv names the variable that picks the large profile.
const scaleProfileEnv = "KWATCH_SCALE_PROFILE"

// activeScaleProfile is the profile the budget test measures.
func activeScaleProfile() scaleProfile {
	if os.Getenv(scaleProfileEnv) == "large" {
		return scaleLarge
	}
	return scaleShort
}
