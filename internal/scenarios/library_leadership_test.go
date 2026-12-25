package scenarios

import "time"

// leadershipMessage is how a controller-runtime operator exits when its
// Lease was not renewed.
const leadershipMessage = `ERROR setup problem running manager ` +
	`{"error": "leader election lost"}`

// leadersLostTogether: three operators of unrelated teams stop within a
// minute, each because the API server did not renew its Lease in time.
func leadersLostTogether() scenario {
	return leadersLost(expectation{
		Name: "operators-lose-leadership-together",
		Description: "Three unrelated operators crash together, each " +
			"saying that it lost its leader election.",
		Root: "apiserver//kube-apiserver", Tier: "notify", MaxMessages: 1,
		MustNotBlame: []string{"node//n1", "deployment/keda/scaler",
			"deployment/gitops/syncer", "deployment/certs/issuer"},
		Tail: duration(5 * time.Minute),
	}, 3)
}

// oneLeaderLost is its look-alike: one operator alone, which may have
// starved itself. The API server is not blamed.
func oneLeaderLost() scenario {
	return leadersLost(expectation{
		Name: "one-operator-loses-leadership",
		Description: "One operator of three crashes saying that it lost " +
			"its leader election; the others run.",
		Root: "deployment/keda/scaler", Tier: "notify", MaxMessages: 2,
		MustNotBlame: []string{"apiserver//kube-apiserver", "node//n1"},
		Tail:         duration(5 * time.Minute),
	}, 1)
}

func leadersLost(expect expectation, lost int) scenario {
	return scenario{expect: expect, build: func(c *cluster) {
		c.list(c.node("n1", "zone-a"))
		operators := []*workload{
			c.deployment("keda", "scaler", "registry.example.com/scaler:1", 1),
			c.deployment("gitops", "syncer", "registry.example.com/syncer:1", 1),
			c.deployment("certs", "issuer", "registry.example.com/issuer:1", 1),
		}
		for _, w := range operators {
			c.list(w.objects())
			c.list(w.pod(0, "n1", running))
		}
		c.after(10 * time.Minute)
		for round := int32(1); round <= 5; round++ {
			for _, w := range operators[:lost] {
				c.update(w.pod(0, "n1", running, crashLoop(1, "Error",
					leadershipMessage, round)))
				w.setReady(0)
				c.update(w.objects())
				c.after(5 * time.Second)
			}
			c.after(time.Minute)
		}
	}}
}
