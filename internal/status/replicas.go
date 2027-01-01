package status

import (
	"strconv"
	"strings"
)

// Replicas is kwatch's own replicas as the pod that leads sees them.
// Expected is how many standbys the StatefulSet asks for (its replicas
// less one) and Synced how many have the whole state now. Zones are the
// zones the placed replicas run in and ClusterZones how many zones the
// cluster's nodes are in. Warning is the one line about kwatch's own
// setup /status shows: every replica runs in one zone, so a zone outage
// stops kwatch. It is a fact about kwatch, not advice about the cluster.
type Replicas struct {
	Expected     int      `json:"expected"`
	Synced       int      `json:"synced"`
	Leader       string   `json:"leader"`
	Zones        []string `json:"zones,omitempty"`
	ClusterZones int      `json:"clusterZones,omitempty"`
	Warning      string   `json:"warning,omitempty"`
}

// writeReplicas renders the replicas section; nothing outside replica
// mode.
func (r Report) writeReplicas(b *strings.Builder) {
	p := r.Replicas
	if p == nil {
		return
	}
	line(b, "")
	head := "Replicas: leader " + p.Leader
	if p.Expected == 0 {
		head += ", no standbys"
	} else {
		head += ", " + strconv.Itoa(min(p.Synced, p.Expected)) + " of " +
			strconv.Itoa(p.Expected) + " " + noun(p.Expected, "standby") +
			" synced"
	}
	line(b, head)
	if len(p.Zones) > 0 {
		line(b, "  "+noun(len(p.Zones), "Zone")+": "+
			strings.Join(p.Zones, ", "))
	}
	if p.Warning != "" {
		line(b, "  "+p.Warning)
	}
}
