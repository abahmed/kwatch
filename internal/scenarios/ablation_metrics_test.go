package scenarios

import "github.com/abahmed/kwatch/internal/rootcause/explain"

// The metrics scorer is the only reason a ready, saturated workload is
// named: without it the candidate sits below the floor and the labelled
// root is lost.
func init() {
	ablations = append(ablations, struct {
		name      string
		ablation  explain.Ablation
		scenarios []string
	}{"the metrics scorer", explain.Ablation{
		Scorers: []string{"metrics"}},
		[]string{"called-backend-saturated-throttled"}})
}
