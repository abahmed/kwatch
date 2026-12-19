package kube

import (
	"context"
	"strings"
	"sync"
	"time"

	"k8s.io/client-go/informers"

	"github.com/abahmed/kwatch/internal/inventory"
)

// scaleGateInterval is how often the Event informers of tools that are
// not installed are checked again, so a tool installed later is read
// without a restart.
const scaleGateInterval = time.Minute

// groupServer tells whether the cluster serves an API group (the
// DynamicSource does).
type groupServer interface {
	ServesGroup(group string) bool
}

// toolNeed says what must be in the cluster before the Normal events of
// a reason are worth an informer. The zero value needs nothing: the
// autoscalers' own reasons are always read.
type toolNeed struct {
	// group is an API group the tool installs.
	group string
	// workload is a name the tool's Deployment, Job or CronJob
	// contains, for a tool that installs no API group.
	workload string
}

// needOf is what the events of a disruption row need.
func needOf(row DisruptionEvent) toolNeed {
	switch {
	case row.Source == "karpenter":
		return toolNeed{group: "karpenter.sh"}
	case row.Reason == "EvictedByVPA":
		return toolNeed{group: "autoscaling.k8s.io"}
	case row.Source == deschedulerSource:
		return toolNeed{workload: "descheduler"}
	}
	return toolNeed{}
}

// reasonNeed is the need of a kept Normal reason; the reason is read
// whenever any of its rows needs nothing.
func reasonNeed(reason string) toolNeed {
	var need toolNeed
	found := false
	for _, row := range DisruptionEvents {
		if row.Reason != reason {
			continue
		}
		n := needOf(row)
		if n == (toolNeed{}) {
			return n
		}
		need, found = n, true
	}
	if !found {
		return toolNeed{}
	}
	return need
}

// toolInstalled reports whether the tool a reason needs is in the
// cluster, as far as the source can tell.
func (s *Source) toolInstalled(need toolNeed) bool {
	if need == (toolNeed{}) {
		return true
	}
	if need.group != "" {
		g, ok := s.cfg.Dynamic.(groupServer)
		return ok && g.ServesGroup(need.group)
	}
	if s.cfg.Model == nil {
		return false
	}
	for _, kind := range []inventory.Kind{
		KindDeployment, KindCronJob, KindJob,
	} {
		for _, id := range s.cfg.Model.Entities(kind) {
			if strings.Contains(id.Name, need.workload) {
				return true
			}
		}
	}
	return false
}

// scaleGate holds the Normal-event informers opened so far.
type scaleGate struct {
	mu        sync.Mutex
	open      map[string]bool
	factories []informers.SharedInformerFactory
}

// openScaleEvents starts the Event informer of every kept reason whose
// tool is installed and that is not running yet. It reports whether
// every reason is running.
func (s *Source) openScaleEvents(ctx context.Context) bool {
	s.scale.mu.Lock()
	defer s.scale.mu.Unlock()
	if s.scale.open == nil {
		s.scale.open = map[string]bool{}
	}
	all := true
	for _, reason := range keptNormalReasons {
		if s.scale.open[reason] {
			continue
		}
		if !s.toolInstalled(reasonNeed(reason)) {
			all = false
			continue
		}
		factory, err := scaleEventFactory(
			s.cfg, reason, s.eventHandler())
		if err != nil {
			all = false
			continue
		}
		s.scale.open[reason] = true
		s.scale.factories = append(s.scale.factories, factory)
		factory.Start(ctx.Done())
	}
	return all
}

// watchScaleEvents opens the Event informers now and again every
// scaleGateInterval until all are open or ctx ends.
func (s *Source) watchScaleEvents(ctx context.Context) {
	ticker := time.NewTicker(scaleGateInterval)
	defer ticker.Stop()
	for !s.openScaleEvents(ctx) {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
