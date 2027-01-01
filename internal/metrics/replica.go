package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	replicaRepairsDesc = prometheus.NewDesc(
		"kwatch_replica_repairs_total",
		"Stuck standby replicas the leader repaired, by action",
		[]string{"action"}, nil)

	// replicaRepairActions: disk_replaced (a standby's claim and pod
	// deleted so the StatefulSet creates both again); pod_force_deleted
	// (a standby stuck stopping on a lost node deleted at once).
	replicaRepairActions = [...]string{"disk_replaced", "pod_force_deleted"}
)

// IncReplicaRepair records one repair; an unknown action is not
// counted, so the label set stays fixed.
func (r *Registry) IncReplicaRepair(action string) {
	for i, allowed := range replicaRepairActions {
		if action == allowed {
			r.ReplicaRepairs[i].Add(1)
			return
		}
	}
}

func (r *Registry) describeReplica(ch chan<- *prometheus.Desc) {
	ch <- replicaRepairsDesc
}

func (r *Registry) collectReplica(ch chan<- prometheus.Metric) {
	for i, action := range replicaRepairActions {
		ch <- prometheus.MustNewConstMetric(
			replicaRepairsDesc, prometheus.CounterValue,
			float64(r.ReplicaRepairs[i].Load()), action,
		)
	}
}
