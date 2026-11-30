package app

import (
	"context"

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

// keptLogs is the keep the crash-log round fills and the investigation
// reads, made on first use.
func (p *pipelineBuild) keptLogs() *kube.LogKeep {
	if p.logKeep == nil {
		p.logKeep = kube.NewLogKeep()
	}
	return p.logKeep
}
