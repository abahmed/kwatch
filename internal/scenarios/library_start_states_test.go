package scenarios

import (
	"time"

	"k8s.io/apimachinery/pkg/types"
)

// startStateCase is a workload whose only pod stays in one state from its
// first start. Nothing else is wrong, so the workload is the cause.
type startStateCase struct {
	name, description string
	state             func(restarts int32) podState
}

func stays(reason, message string) func(int32) podState {
	return func(int32) podState { return waiting(reason, message) }
}

func exits(code int32) func(int32) podState {
	return func(restarts int32) podState {
		return crashLoop(code, "Error", "", restarts)
	}
}

func startStateCases() []startStateCase {
	return []startStateCase{
		{"image-never-pulled-and-absent", "A pod that must never pull its " +
			"image runs on a node without it.", stays("ErrImageNeverPull",
			"Container image \"registry.example.com/worker:3\" is not "+
				"present with pull policy of Never")},
		{"image-cannot-be-inspected", "The container runtime cannot read " +
			"the image it pulled.", stays("ImageInspectError",
			"Failed to inspect image \"registry.example.com/worker:3\": "+
				"rpc error: code = Unknown desc = layer not known")},
		{"start-hook-fails", "The kubelet's hook before the start of a " +
			"container fails.", stays("PreStartHookError",
			"internal lifecycle hook failed")},
		{"command-not-found-exit", "A start script calls a program the " +
			"image does not have.", exits(127)},
		{"bus-error-exit", "A program is stopped by a bus error.",
			exits(135)},
		{"illegal-instruction-exit", "A program built for another CPU is " +
			"stopped by an illegal instruction.", exits(132)},
		{"floating-point-exit", "A program divides by zero.", exits(136)},
		{"killed-without-memory-limit", "A program is killed at every " +
			"start and nothing says why.", exits(137)},
	}
}

func startStateScenarios() []scenario {
	out := []scenario{startupProbeNeverPasses()}
	for _, s := range startStateCases() {
		out = append(out, s.scenario())
	}
	return out
}

func (s startStateCase) scenario() scenario {
	return scenario{
		expect: expectation{Name: s.name, Description: s.description,
			Root: "deployment/jobs/worker", Tier: notifyTier, MaxMessages: 2,
			MustNotBlame: []string{"node//n1", "node//n2"},
			Tail:         duration(10 * time.Minute)},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-b"))
			c.after(time.Hour)
			w := c.deployment("jobs", "worker",
				"registry.example.com/worker:3", 1)
			w.setReady(0)
			c.create(w.objects())
			created := c.now
			for restarts := range int32(5) {
				pod := w.pod(0, "n1", createdAt(created),
					s.state(restarts+1))
				if restarts == 0 {
					c.create(pod)
				} else {
					c.update(pod)
				}
				c.after(time.Minute)
			}
		},
	}
}

// startupProbeNeverPasses: the container runs and never answers its
// startup probe.
func startupProbeNeverPasses() scenario {
	return scenario{
		expect: expectation{Name: "startup-probe-never-passes",
			Description: "A container runs but never answers its " +
				"startup probe.",
			Root: "deployment/jobs/worker", Tier: notifyTier, MaxMessages: 2,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(10 * time.Minute)},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			c.after(time.Hour)
			w := c.deployment("jobs", "worker",
				"registry.example.com/worker:3", 1)
			w.setReady(0)
			c.create(w.objects())
			created := c.now
			pod := w.pod(0, "n1", createdAt(created), notReady)
			c.create(pod)
			for i := range int32(8) {
				c.after(30 * time.Second)
				event := c.warningEvent(pod, "Pod", "Unhealthy",
					"Startup probe failed: HTTP probe failed with "+
						"statuscode: 503", "kubelet", (i+1)*3)
				event.InvolvedObject.FieldPath = "spec.containers{app}"
				event.UID = types.UID(c.n("startup-probe"))
				c.warn(event)
			}
		},
	}
}
