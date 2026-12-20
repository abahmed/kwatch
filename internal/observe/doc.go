// Package observe reads evidence from the metrics and log backends of
// the cluster, read-only, for an investigation. In: an endpoint (set in
// configuration or found as a Service of the inventory) and a query.
// Out: bounded series and lines. Two query APIs cover the common
// products: the Prometheus HTTP API (Prometheus, Thanos, Mimir, Cortex,
// VictoriaMetrics) and the Loki API. Every read is a GET with a
// timeout, a response size cap and a cap on series, points and lines;
// no request ever follows a redirect, so a credential goes only to the
// host it was configured for. The package is a leaf: it imports no
// other kwatch package, and redaction of what it returns is the
// caller's job.
package observe
