package scenarios

import "time"

// fluxChartVersionMissing: a Flux HelmRelease asks for a chart version its
// repository does not have. Flux makes a HelmChart for it, which fails with
// the reason; the HelmRelease only says that the HelmChart is not ready.
func fluxChartVersionMissing() scenario {
	return scenario{
		expect: expectation{
			Name: "flux-chart-version-missing",
			Description: "A Flux HelmRelease waits for its HelmChart, " +
				"whose chart version does not exist: one incident on " +
				"the HelmChart.",
			Root: "helmchart.source.toolkit.fluxcd.io/shop/shop-web",
			Tier: "notify", MaxMessages: 1,
			MustNotBlame: []string{
				"helmrelease.helm.toolkit.fluxcd.io/shop/web"},
			Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			c.after(time.Minute)
			missing := "invalid chart reference: no 'web' chart with " +
				"version matching '99.0.0' found"
			chart := g17Obj(c, "source.toolkit.fluxcd.io/v1", "HelmChart",
				"shop", "shop-web", map[string]any{})
			clusterCondition(chart, "Ready", "False",
				"InvalidChartReference", missing, c.now)
			release := g17Obj(c, "helm.toolkit.fluxcd.io/v2",
				"HelmRelease", "shop", "web", map[string]any{})
			clusterCondition(release, "Ready", "False", "SourceNotReady",
				"HelmChart '"+c.n("shop")+"/"+c.n("shop-web")+
					"' is not ready: "+missing, c.now)
			c.create(chart)
			c.create(release)
		},
	}
}
