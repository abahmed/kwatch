#!/bin/sh

set -eu

root_dir=$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)
cd "$root_dir"

manifest=deploy/deploy.yaml

require() {
	grep -Fq "$1" "$manifest" || {
		echo "manifest parity: $2" >&2
		exit 1
	}
}

# One StatefulSet: the Lease holder leads, the other pods are standbys
# with a volume each. No replica count, so kubectl scale survives
# kubectl apply, and no storage class, so the cluster default is used.
require 'kind: StatefulSet' "kwatch must run as a StatefulSet"
require 'podManagementPolicy: Parallel' "the pods must start in parallel"
require 'volumeClaimTemplates:' "each pod needs a claim of its own"
require 'whenScaled: Delete' "a scaled-away pod must take its claim along"
require 'minReadySeconds: 10' "a pod must stay ready before it counts"
require 'serviceName: kwatch-replicas' "the StatefulSet's Service is missing"
require 'clusterIP: None' "the replicas Service must be headless"
require 'publishNotReadyAddresses: true' \
	"a standby that catches up must keep its DNS name"
require 'name: kwatch-replica-ca' "replica CA Secret and Role are missing"
require 'name: kwatch-replicas' "the StatefulSet and role-label Role is missing"
require 'name: kwatch-replica-disks' "the standby repair Role is missing"
require 'path: /availabilityz' "availability probe is missing"
# 60 seconds to stop plus 90 for the handover to a standby.
require 'terminationGracePeriodSeconds: 150' \
	"shutdown grace must cover the stop and the handover"
if grep -Eq '^  replicas:' "$manifest"; then
	echo "manifest parity: the raw StatefulSet must not set replicas" >&2
	exit 1
fi
if grep -Fq 'storageClassName' "$manifest"; then
	echo "manifest parity: the raw claims must use the default class" >&2
	exit 1
fi
require 'name: kwatch-leader-election' "Lease RBAC is missing"
require 'name: kwatch-restart-evidence' "own-namespace pod get is missing"
require '  resources: ["nodes"]' "node get is missing"
require '  resources: ["namespaces"]' "namespace get is missing"
require 'readOnlyRootFilesystem: true' "read-only filesystem is missing"
require 'mountPath: /var/lib/kwatch' "state volume is not mounted"
require 'tolerationSeconds: 30' "fast node-failure tolerations are missing"
# The raw manifest uses the chart's rbac.mode=least-privilege list: an
# explicit list/watch set and get only on the few objects kwatch reads one
# at a time. A wildcard anywhere would also match subresources such as
# pods/exec and nodes/proxy.
require '  verbs: ["list", "watch"]' "raw ClusterRole must be list/watch"
if grep -Fq 'resources: ["*"]' "$manifest" ||
	grep -Fq 'apiGroups: ["*"]' "$manifest"; then
	echo "manifest parity: raw ClusterRole must not use wildcards" >&2
	exit 1
fi
require 'name: kwatch-digest-key' "digest key Secret and Role are missing"
require 'name: kwatch-state-key' "state key Secret and Role are missing"
require 'kind: NetworkPolicy' "the NetworkPolicy is missing"
# Kubelet stats are read from each kubelet directly, never through the
# API server proxy.
require '  resources: ["nodes/stats", "nodes/metrics", "pods/log"]' \
	"kubelet stats RBAC is missing"
if grep -Fq '"nodes/proxy"' "$manifest"; then
	echo "manifest parity: nodes/proxy must not be granted" >&2
	exit 1
fi
# Get and update only on kwatch's own Lease.
require '  resourceNames: ["kwatch-leader"]' \
	"Lease get/update must be limited to the Lease name"
if grep -Fq 'karpenter.sh/do-not-disrupt: "true"' "$manifest"; then
	echo "manifest parity: do-not-disrupt must not be a default" >&2
	exit 1
fi
require 'cluster-autoscaler.kubernetes.io/safe-to-evict: "false"' \
	"pod must ask the cluster autoscaler not to evict it"
require 'memory: "768Mi"' "memory limit must be 768Mi"
require 'cpu: "1"' "cpu limit must be 1 (matches the chart)"
# Both probes need a timeout that survives a busy pod; the chart sets 3s.
# Anchored: a bare match would also count timeoutSeconds: 30 or 300.
probe_timeouts=$(grep -Ec 'timeoutSeconds: 3[[:space:]]*$' "$manifest" || true)
if [ "$probe_timeouts" -lt 2 ]; then
	echo "manifest parity: liveness and readiness need timeoutSeconds: 3" >&2
	exit 1
fi
require 'name: KWATCH_MEMORY_LIMIT' "memory limit is not passed to kwatch"
if grep -Fq 'name: GOMEMLIMIT' "$manifest"; then
	echo "manifest parity: GOMEMLIMIT is derived from the limit" >&2
	exit 1
fi
# A drain evicts one kwatch pod at a time.
require 'kind: PodDisruptionBudget' "the PodDisruptionBudget is missing"
require 'maxUnavailable: 1' "the PodDisruptionBudget must allow one eviction"

# Compare the important StatefulSet and RBAC fields of the raw manifest with
# the chart rendered with rbac.mode=least-privilege (the default) and a
# license key set (the raw manifest reads the license Secret). The check Job
# and its access are left out: the installer runs that check for the raw
# manifests. scripts/manifestfields prints both as sorted "path = value"
# lines. Differences listed in the allowlist are
# intentional: the raw manifest is the core install only (see its header),
# and it mounts a Secret where the chart mounts its ConfigMap.
if ! command -v helm >/dev/null 2>&1; then
	if [ "${CI:-}" = true ]; then
		echo "manifest parity: helm is required in CI" >&2
		exit 1
	fi
	echo "manifest parity: SKIP chart comparison (helm is not installed)"
	echo "manifest parity: PASS"
	exit 0
fi
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM
go build -o "$tmp/manifestfields" ./scripts/manifestfields
helm template kwatch deploy/chart --namespace kwatch \
	--set license.key=parity --set license.check.enabled=false \
	>"$tmp/chart.yaml"
printf '%s\n' \
	'Role kwatch-config-overlay ' \
	'container kwatch.env KWATCH_CRD_ENABLED ' \
	'container kwatch.env KWATCH_DASHBOARD_ENABLED ' \
	'container kwatch.env KWATCH_DASHBOARD_TRUSTED_PROXIES ' \
	'container kwatch.env KWATCH_FLIGHT_TEXT ' \
	'volume config-volume ' >"$tmp/allow"
"$tmp/manifestfields" "$manifest" | grep -vF -f "$tmp/allow" >"$tmp/raw.txt"
"$tmp/manifestfields" "$tmp/chart.yaml" | grep -vF -f "$tmp/allow" \
	>"$tmp/chart.txt"
if ! diff -u "$tmp/raw.txt" "$tmp/chart.txt" >"$tmp/diff.txt"; then
	echo "manifest parity: deploy/deploy.yaml (-) and the chart (+) differ:" \
		>&2
	cat "$tmp/diff.txt" >&2
	exit 1
fi

# deploy-no-secrets.yaml is the same install without Secret access: it
# must match the chart rendered with watch.secrets=false.
helm template kwatch deploy/chart --namespace kwatch \
	--set license.key=parity --set license.check.enabled=false \
	--set watch.secrets=false >"$tmp/chart-ns.yaml"
"$tmp/manifestfields" deploy/deploy-no-secrets.yaml |
	grep -vF -f "$tmp/allow" >"$tmp/raw-ns.txt"
"$tmp/manifestfields" "$tmp/chart-ns.yaml" | grep -vF -f "$tmp/allow" \
	>"$tmp/chart-ns.txt"
if ! diff -u "$tmp/raw-ns.txt" "$tmp/chart-ns.txt" >"$tmp/diff-ns.txt"; then
	echo "manifest parity: deploy/deploy-no-secrets.yaml (-) and the" \
		"chart (+) differ:" >&2
	cat "$tmp/diff-ns.txt" >&2
	exit 1
fi

echo "manifest parity: PASS"
