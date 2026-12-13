#!/bin/sh
# Sourced by test-kind-scenarios.sh. Samples the Kwatch pods while the
# scenarios run, so a stall shows where Kwatch stopped:
#
#   kwatch/metrics-series/<pod>.prom      selected /metrics lines every
#                                         DIAG_INTERVAL seconds, each scrape
#                                         headed by "# scrape <UTC time>"
#   kwatch/goroutines/<pod>-<time>.txt.gz goroutine dumps (every fifth
#                                         scrape, on a failed scenario and
#                                         at the end of a failed run)
#
# Both go through the API server's pod proxy, so no port-forward is needed.
# The goroutine dump exists only in the licensetest e2e image, switched on
# by KWATCH_DEBUG_GOROUTINES=true.

: "${DIAG_INTERVAL:=60}"
: "${DIAG_DUMP_EVERY:=5}"

diag_metrics_filter='^(# scrape|go_goroutines|kwatch_pipeline_|'
diag_metrics_filter="${diag_metrics_filter}kwatch_incidents_|"
diag_metrics_filter="${diag_metrics_filter}kwatch_watcher_|"
diag_metrics_filter="${diag_metrics_filter}kwatch_informer_|"
diag_metrics_filter="${diag_metrics_filter}kwatch_panics_|"
diag_metrics_filter="${diag_metrics_filter}kwatch_component_|"
diag_metrics_filter="${diag_metrics_filter}kwatch_unexplained_|"
diag_metrics_filter="${diag_metrics_filter}kwatch_delivery_notifications_)"

diag_pods() {
	kubectl -n kwatch get pods -l app=kwatch \
		-o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' \
		2>/dev/null || true
}

diag_proxy() {
	kubectl get --raw \
		"/api/v1/namespaces/kwatch/pods/$1:8060/proxy/$2" 2>&1
}

# diag_scrape appends one filtered metrics sample per Kwatch pod.
diag_scrape() {
	mkdir -p "$ARTIFACTS/kwatch/metrics-series"
	stamp=$(date -u +%Y-%m-%dT%H:%M:%SZ)
	for pod in $(diag_pods); do
		{
			printf '# scrape %s\n' "$stamp"
			diag_proxy "$pod" metrics | grep -E "$diag_metrics_filter" ||
				true
		} >>"$ARTIFACTS/kwatch/metrics-series/$pod.prom"
	done
}

# diag_dump saves a gzipped goroutine dump of every Kwatch pod.
diag_dump() {
	mkdir -p "$ARTIFACTS/kwatch/goroutines"
	stamp=$(date -u +%Y%m%dT%H%M%SZ)
	for pod in $(diag_pods); do
		diag_proxy "$pod" debug/goroutines | sanitize_text |
			gzip -c >"$ARTIFACTS/kwatch/goroutines/$pod-$stamp.txt.gz" ||
			true
	done
}

sanitize_text() {
	if [ -n "$sanitize_bin" ]; then
		"$sanitize_bin"
	else
		cat
	fi
}

# diag_sampler runs until it is killed. A scenario that failed (a
# "--- FAIL" line in the Go test log) triggers one extra dump per line.
diag_sampler() {
	tick=0
	failed_seen=0
	while :; do
		diag_scrape
		failures=$(grep -c -- '--- FAIL' "$ARTIFACTS/go-test.log" \
			2>/dev/null || true)
		failures=${failures:-0}
		if [ "$failures" -gt "$failed_seen" ] ||
			[ $((tick % DIAG_DUMP_EVERY)) -eq 0 ]; then
			diag_dump
			failed_seen=$failures
		fi
		tick=$((tick + 1))
		sleep "$DIAG_INTERVAL"
	done
}
