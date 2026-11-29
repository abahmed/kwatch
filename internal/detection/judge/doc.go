// Package judge holds the small failure judgements that several layers
// make about the same inventory facts: how a container's last run ended,
// whether it has a memory limit, whether a workload or Service has none
// of its pods ready. Each judgement lives here once so a detector, the
// root-cause rules, the incident manager, the messages and the dashboard
// tell the same facts alike.
//
// In: inventory entities and the Kubernetes attribute vocabulary. Out:
// plain predicates read by detection, rootcause, incident,
// notification/compose, pipeline and the dashboard. It reads only the
// inventory, so every layer, detection included, can import it.
// Judgements over failure modes are methods of detection.Mode.
package judge
