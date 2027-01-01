package app

import (
	"context"
	"time"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// newLogSampler builds the round that samples the logs of Running and
// Ready pods for a burst of errors. It shares the pipeline's model, clock
// and observation queue and reads logs through the application-owned
// Kubernetes client.
func (p *pipelineBuild) newLogSampler(
	submit kube.Submit,
) *kube.LogSampleRound {
	return kube.NewLogSampleRound(kube.LogSampleConfig{
		Logs:   kube.LogReader{Client: p.deps.clients.Kubernetes},
		Model:  p.model,
		Now:    p.clock.Now,
		Submit: submit,
		Paused: p.deps.clients.Pressure.High,
		Usual:  p.usualLines(),
		// The windows outlive a restart (log_sample_save.go).
		Store: newSampleWindowStore(p.state),
	})
}

// logRunners are the rounds that read container logs: the crash-log
// round while investigation reads logs, and the sample of healthy pods
// unless investigation.sampleLogs turns it off.
func (p *pipelineBuild) logRunners(
	submit kube.Submit,
) []func(context.Context) {
	var out []func(context.Context)
	if crashLogsEnabled(p.deps) {
		logs := kube.LogReader{Client: p.deps.clients.Kubernetes}
		p.crashLogs = kube.NewCrashLogRound(kube.CrashLogConfig{
			Logs:    logs,
			Current: logs,
			Model:   p.model,
			Now:     p.clock.Now,
			Submit:  submit,
			Paused:  p.deps.clients.Pressure.High,
			Keep:    p.keptLogs(),
			Usual:   p.usualLines(),
			// The kept lines outlive a restart (log_keep_save.go).
			KeepStore: newKeptLogStore(p.state),
		})
		out = append(out, p.crashLogs.Run)
	}
	if logSamplingEnabled(p.deps) {
		out = append(out, p.newLogSampler(submit).Run)
	}
	return out
}

// usualLines are the errors healthy pods write, made on first use: the
// sampler learns them, and what reads the log of a failed run skips them.
func (p *pipelineBuild) usualLines() *kube.UsualLines {
	if p.usual == nil {
		p.usual = kube.NewUsualLines(p.model, p.clock.Now)
	}
	return p.usual
}

// keptLogs is the keep the crash-log round fills and the investigation
// reads, made on first use.
func (p *pipelineBuild) keptLogs() *kube.LogKeep {
	if p.logKeep == nil {
		p.logKeep = kube.NewLogKeep()
	}
	return p.logKeep
}

// newReleaseRound builds the round that keeps what each workload's pods
// measure on its version and on the one before.
func (p *pipelineBuild) newReleaseRound(
	submit kube.Submit,
) *kube.ReleaseRound {
	return kube.NewReleaseRound(kube.ReleaseRoundConfig{
		Model: p.model, Now: p.clock.Now, Submit: submit})
}

// newTrafficRound builds the round that reads what the ingress and
// gateway pods counted per Service.
func (p *pipelineBuild) newTrafficRound(
	submit kube.Submit,
) *kube.TrafficRound {
	return kube.NewTrafficRound(p.pageRoundConfig(submit))
}

// newStoreRound builds the round that reads what databases, caches and
// queues say about themselves.
func (p *pipelineBuild) newStoreRound(submit kube.Submit) *kube.StoreRound {
	return kube.NewStoreRound(p.pageRoundConfig(submit))
}

// pageRoundConfig is what the rounds that read metrics pages need.
func (p *pipelineBuild) pageRoundConfig(
	submit kube.Submit,
) kube.TrafficRoundConfig {
	return kube.TrafficRoundConfig{
		Model: p.model, Pages: kube.NewPageReader(p.deps.clients.ProbeHTTP),
		Now: p.clock.Now, Submit: submit,
		Paused: p.deps.clients.Pressure.High,
	}
}

// waitFor pauses for d unless ctx ends first.
func waitFor(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
