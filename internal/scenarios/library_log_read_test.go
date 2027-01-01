package scenarios

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// logReadScenarios are failures told only by how a log is read: which
// line is a stack frame, and which failing call a run belongs to.
func logReadScenarios() []scenario {
	return []scenario{crashLogWithCallerField(),
		callFailsBesideChronicTimeout()}
}

// callerFieldLog is the previous log of a program that writes JSON with
// a "caller" field, as structured loggers do.
var callerFieldLog = []string{
	`{"level":"info","ts":1735552800.1,"caller":"cmd/main.go:30",` +
		`"msg":"starting"}`,
	`{"level":"fatal","ts":1735552800.2,"caller":"cmd/main.go:41",` +
		`"msg":"cannot start","error":"open /etc/app/config.yaml: ` +
		`no such file or directory"}`,
}

// crashLogWithCallerField: a Deployment crashes at start, and its
// previous log is JSON whose every line names the source position it
// was written from. The error line is the one quoted, not taken for a
// stack frame and skipped.
func crashLogWithCallerField() scenario {
	return scenario{
		expect: expectation{
			Name: "crash-log-lines-with-caller-field",
			Description: "A Deployment crashes at start; its previous " +
				"log is JSON with a caller field on every line, and " +
				"the fatal line names the missing config file.",
			Root: "deployment/shop/api-service", Tier: "notify",
			MaxMessages:  3,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			w := c.deployment("shop", "api-service",
				"registry.example.com/api-service:4.2", 1)
			c.list(w.objects())
			c.list(w.pod(0, "n1"))
			c.after(10 * time.Minute)
			for restarts := int32(1); restarts <= 5; restarts++ {
				pod := w.pod(0, "n1", crashLoop(1, "Error", "", restarts))
				c.update(pod)
				w.setReady(0)
				c.update(w.objects())
				c.emit(kube.CrashLogObservation(kube.ContainerID(
					pod.Namespace, pod.Name, "app"), c.now,
					callerFieldLog))
				c.after(time.Minute)
			}
		},
	}
}

// Lines of the workload that has failed to export its traces for as
// long as it has run, and of the database call that later fails too.
const (
	chronicExportLine = "error: exporting spans to 10.0.4.2:4317: " +
		"context deadline exceeded"
	databaseRefusedLine = "error: dial tcp 10.0.9.5:5432: connect: " +
		"connection refused"
)

// callFailsBesideChronicTimeout: a Ready workload has failed to export
// its traces in every window it was read, which it lives with. Then its
// calls to a database begin to be refused. The refused calls are a new
// failure of their own, not more of the chronic one: they are told.
func callFailsBesideChronicTimeout() scenario {
	return scenario{
		expect: expectation{
			Name: "call-fails-beside-chronic-timeout",
			Description: "A Ready Deployment has timed out exporting " +
				"traces in every log window; later its database calls " +
				"begin to be refused while the export keeps failing.",
			Root: rootUnknown, Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			w := c.deployment("shop", "api-service",
				"registry.example.com/api-service:4.2", 1)
			c.list(w.objects())
			c.list(w.pod(0, "n1"))
			id := inventory.CoreID(kube.KindDeployment, "shop",
				w.deployment.Name)
			var sampled [][]string
			for i := range 14 {
				window := []string{"info: request served",
					chronicExportLine, chronicExportLine}
				if i >= 8 {
					window = append(window, databaseRefusedLine,
						databaseRefusedLine, databaseRefusedLine)
				}
				sampled = append(sampled, window)
				c.emit(kube.LogSampleObservation(id, c.now, sampled))
				c.after(2 * time.Minute)
			}
		},
	}
}
