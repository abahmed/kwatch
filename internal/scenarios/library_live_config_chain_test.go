package scenarios

import "time"

// liveEditedConfigBehindCallers: a ConfigMap edit is loaded by a restart of
// db, which then crashes; api and front call db and stop. Every one of
// them fails for the edit: one story, not one of the config and one of
// the deployment that takes turns with it.
func liveEditedConfigBehindCallers() scenario {
	return scenario{
		expect: g2Exp("live-edited-config-behind-callers",
			"A ConfigMap edit loaded by a restart crashes db; api and "+
				"front print that db refuses the connection.",
			"configmap/shop/db-config", "notify", "deployment/shop/db",
			"deployment/shop/api", "deployment/shop/front", "node//n1").
			budget(2).tail(10 * time.Minute),
		build: buildLiveEditedConfig,
	}
}

func buildLiveEditedConfig(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	config := configMap(c, "shop", "db-config", map[string]string{
		"V": "good"})
	c.list(config)
	apps := map[string]*workload{}
	for i, name := range []string{"db", "api", "front"} {
		w := c.deployment("shop", name,
			"registry.example.com/"+name+":1", 1)
		if name == "db" {
			configTemplate(w, advEnvFromConfigMap(config.Name))
		}
		service := clusterService(c, "shop", name, 8080)
		service.Spec.ClusterIP = "10.96.5." + string(rune('1'+i))
		service.Spec.ClusterIPs = []string{service.Spec.ClusterIP}
		c.list(w.objects())
		c.list(w.pod(0, "n1"), service,
			clusterSlice(c, "shop", name, w.pod(0, "n1")))
		apps[name] = w
	}
	c.after(5 * time.Minute)
	config = last(c, config)
	config.Data["V"] = "rocksdb9"
	c.update(config)
	c.after(3 * time.Second)
	old := apps["db"].pod(0, "n1")
	advRestart(c, apps["db"])
	c.remove(old)
	born := c.now
	refused := "wget: can't connect to remote host (10.96.5.1): " +
		"Connection refused"
	for i := int32(1); i <= 14; i++ {
		liveChainCrash(c, apps["db"], "fatal: unknown storage engine "+
			"\"rocksdb9\"", i, createdAt(born))
		c.after(2 * time.Second)
		liveChainCrash(c, apps["api"], refused, i)
		c.after(2 * time.Second)
		liveChainCrash(c, apps["front"], refused, i)
		c.after(40 * time.Second)
	}
}
