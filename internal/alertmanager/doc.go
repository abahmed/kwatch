// Package alertmanager receives the standard Alertmanager webhook (payload
// version 4) on a listener of its own and turns each alert into evidence
// for the pipeline. It reads labels, looks the object up in kwatch's own
// inventory, deduplicates repeats and answers with counts only. It never
// guesses a workload, never calls a URL an alert carries and keeps every
// alert in the cluster.
package alertmanager
