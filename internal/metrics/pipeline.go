package metrics

import "sync/atomic"

// PipelineMetrics shows whether the decision loop is alive: sources
// feeding it (Observations) and the loop finishing iterations (Steps,
// LastStepUnix). Flat Observations mean the sources went quiet; flat
// Steps with rising Observations mean the loop is stuck.
type PipelineMetrics struct {
	Observations atomic.Int64
	Steps        atomic.Int64
	LastStepUnix atomic.Int64
}

func init() {
	scalarMetrics = append(scalarMetrics,
		counter("kwatch_pipeline_observations_total",
			"Observations the sources submitted to the decision loop",
			func(r *Registry) int64 { return r.Pipeline.Observations.Load() }),
		counter("kwatch_pipeline_steps_total",
			"Decision loop iterations completed",
			func(r *Registry) int64 { return r.Pipeline.Steps.Load() }),
		gauge("kwatch_pipeline_last_step_timestamp_seconds",
			"Unix time the decision loop last completed an iteration",
			func(r *Registry) int64 { return r.Pipeline.LastStepUnix.Load() }),
	)
}
