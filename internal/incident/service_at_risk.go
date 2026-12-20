package incident

// ServiceAtRisk reports an incident that takes requests away from
// someone (TrafficLost) or whose user-facing workload has no replica
// ready. Readers that suggest lowering a failure's severity never do
// so for it.
func (inc Incident) ServiceAtRisk() bool {
	return inc.trafficLost || inc.servingDown
}
