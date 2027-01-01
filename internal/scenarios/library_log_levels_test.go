package scenarios

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// infoSyncLine is an info line of a .NET console logger whose words
// count failures that did not happen.
const infoSyncLine = "[08:02:07 INF ] Sync completed - Partners:1 " +
	"PartnersFailed:0 Failed:0 ElapsedMs:306"

// oomInfoLinesNotQuoted: a container is OOMKilled and the only line of
// its previous run that reads like an error is an info line.
func oomInfoLinesNotQuoted() scenario {
	return scenario{
		expect: expectation{
			Name: "oom-info-lines-not-quoted",
			Description: "A container is OOMKilled; its log holds only " +
				"info lines, one of which says Failed:0. No message " +
				"quotes it as the error.",
			Root: "deployment/shop/api-service", Tier: "notify",
			MaxMessages:  4,
			MustNotBlame: []string{"node//n1"},
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			w := c.deployment("shop", "api-service",
				"registry.example.com/api-service:4.2", 1)
			w.rollout(lifecycleMemoryLimit("512Mi"))
			c.list(w.objects())
			c.list(w.pod(0, "n1"))
			c.after(10 * time.Minute)
			oomSpan(c, w, 0, 6*time.Minute)
			pod := w.pod(0, "n1")
			c.emit(kube.CrashLogObservation(inventory.CoreID(
				kube.KindContainer, "shop", pod.Name+"/app"), c.now,
				[]string{"[08:01:11 INF ] Server started", infoSyncLine}))
			oomSpan(c, w, 3, 10*time.Minute)
		},
	}
}

// tracedWindow is one sample window of a .NET service that logs the
// same exception n times, each with its stack trace.
func tracedWindow(n int) []string {
	lines := []string{"[08:00:00 INF ] Request served"}
	for range n {
		lines = append(lines,
			"Amazon.S3.AmazonS3Exception: Access Denied",
			"at Amazon.Runtime.Internal.ErrorHandler.ProcessExceptionAsync"+
				"(IExecutionContext executionContext, Exception exception)",
			"at Amazon.Runtime.Internal.CallbackHandler.InvokeAsync[T]"+
				"(IExecutionContext executionContext)",
			"--- End of inner exception stack trace ---")
	}
	return lines
}

// healthyPodsTracedErrorBurst: the burst quotes the exception, never a
// frame of its trace.
func healthyPodsTracedErrorBurst() scenario {
	return scenario{
		expect: expectation{
			Name: "healthy-pods-traced-error-burst",
			Description: "All replicas are Running and Ready while the " +
				"log repeats an exception with its stack trace.",
			Root: "deployment/shop/orders", Tier: "notify",
			MaxMessages:  2,
			MustNotBlame: []string{"node//n1"},
		},
		build: func(c *cluster) {
			app := logBurstApp(c)
			id := inventory.CoreID(kube.KindDeployment, "shop",
				app.deployment.Name)
			c.after(time.Minute)
			var windows [][]string
			for _, n := range []int{0, 0, 0, 0, 0, 0, 60} {
				windows = append(windows, tracedWindow(n))
				c.emit(kube.LogSampleObservation(id, c.now, windows))
				c.after(2 * time.Minute)
			}
		},
	}
}
