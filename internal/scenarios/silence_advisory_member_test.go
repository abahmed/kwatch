package scenarios

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/pipeline"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/scope"
)

// A silence for every reason a crash loop fails with keeps it quiet.
// The Deployment's configuration risks (no readiness probe, no memory
// limit) join the incident as advisory members, and the silence does
// not name them: they are not the failure, so they must not bring the
// silenced incident back into scope.
func TestSilenceOutlastsAdvisoryMembers(t *testing.T) {
	rule := config.SilenceRule{Reasons: []string{"CrashLoopBackOff",
		"ContainersNotReady", "DeploymentUnavailable"}}
	runtime := config.RuntimeConfigFor(config.DefaultConfig())
	s, err := scope.New(runtime.Scope(), []config.SilenceRule{rule},
		true, func() time.Time { return time.Time{} })
	if err != nil {
		t.Fatal(err)
	}
	deps := newDependencies()
	deps.InScope = pipeline.IncidentScope(deps.Model, s)
	deps.HeldBy = pipeline.IncidentHold(deps.Model, s)
	result, err := replay.Run(context.Background(),
		stillFailingLog(10*time.Minute, 3*time.Hour), deps,
		replay.Options{SyncAt: scenarioStart, Tail: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	advisory := 0
	for _, p := range deps.Incidents.Incidents() {
		for _, f := range p.Members {
			if f.Advisory {
				advisory++
			}
		}
	}
	if advisory == 0 {
		t.Fatal("no advisory member: the test no longer covers the case")
	}
	for i, m := range result.Messages {
		t.Errorf("message %d at %v despite the silence: %s", i,
			result.Times[i], strings.Join(m.Lines, " | "))
	}
}
