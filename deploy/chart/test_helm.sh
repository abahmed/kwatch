#!/usr/bin/env bash
set -euo pipefail

# Helm chart template tests
cd "$(dirname "$0")"

# The chart needs a license. Every test gets a key, without the check Job,
# unless it sets its own license values; no_key runs helm without one.
no_key() { command helm "$@"; }
helm() {
  case " $* " in
    *" license."*|*"=license."*) command helm "$@" ;;
    " template "*) command helm "$@" \
      --set license.key=KW1-test,license.check.enabled=false ;;
    *) command helm "$@" ;;
  esac
}

echo "=== values.yaml has no duplicate top-level keys ==="
DUP=$(grep -E '^[A-Za-z_][A-Za-z0-9_-]*:' values.yaml | cut -d: -f1 | sort | uniq -d)
[ -z "$DUP" ] || {
  echo "FAIL: duplicate top-level keys in values.yaml: $DUP"; exit 1;
}

echo "=== default template ==="
OUT1=$(helm template test1 . 2>&1)

grep -Fq "livenessProbe" <<<"$OUT1" || {
  echo "FAIL: probes missing"; exit 1;
}
grep -Fq "readinessProbe" <<<"$OUT1" || {
  echo "FAIL: readinessProbe missing"; exit 1;
}
# One StatefulSet, one pod by default; the other pods are standbys.
for want in "kind: StatefulSet" "replicas: 1" "serviceName: test1-kwatch-replicas" \
  "podManagementPolicy: Parallel" "minReadySeconds: 10" "type: RollingUpdate" \
  "volumeClaimTemplates:" "kind: PodDisruptionBudget" "maxUnavailable: 1" \
  "clusterIP: None" "publishNotReadyAddresses: true" \
  "name: kwatch-replica-ca" "name: test1-replicas" "name: test1-replica-disks" \
  "name: KWATCH_POD_INDEX" "name: KWATCH_REPLICA_PORT" "containerPort: 8063" \
  "topologyKey: topology.kubernetes.io/zone"; do
  grep -Fq "$want" <<<"$OUT1" || {
    echo "FAIL: default render lacks: $want"; exit 1;
  }
done
if grep -Eq "^kind: (Deployment|PersistentVolumeClaim)$" <<<"$OUT1"; then
  echo "FAIL: the default render must hold no Deployment or claim"; exit 1;
fi
if grep -Fq "partition:" <<<"$OUT1"; then
  echo "FAIL: the chart must never render a partition"; exit 1;
fi
grep -Fq "path: /availabilityz" <<<"$OUT1" || {
  echo "FAIL: availability probe is missing"; exit 1;
}
# 60 seconds to stop plus 90 for the handover to a standby.
grep -Fq "terminationGracePeriodSeconds: 150" <<<"$OUT1" || {
  echo "FAIL: termination grace period does not cover the handover"; exit 1;
}
# Karpenter's do-not-disrupt pins the node for as long as the pod runs
# (staging showed hundreds of DisruptionBlocked events), so it is opt-in.
if grep -Fq 'karpenter.sh/do-not-disrupt' <<<"$OUT1"; then
  echo "FAIL: do-not-disrupt must not be a default"; exit 1;
fi
OUT_DND=$(helm template test1 . \
  --set-string 'podAnnotations.karpenter\.sh/do-not-disrupt=true' 2>&1)
grep -Fq 'karpenter.sh/do-not-disrupt: "true"' <<<"$OUT_DND" || {
  echo "FAIL: do-not-disrupt must be settable through podAnnotations"; exit 1;
}
grep -Fq 'cluster-autoscaler.kubernetes.io/safe-to-evict: "false"' \
  <<<"$OUT1" || {
  echo "FAIL: pod must ask the cluster autoscaler not to evict it"; exit 1;
}
grep -Fq "mountPath: /var/lib/kwatch" <<<"$OUT1" || {
  echo "FAIL: state volume is not mounted"; exit 1;
}
echo "PASS: default"

echo "=== KwatchConfig overlay with configSecretName ==="
# config.yaml in an operator Secret never sees config.crd.enabled, so the
# chart passes it as KWATCH_CRD_ENABLED.
OUT_CRD_SECRET=$(helm template test-crd . --set configSecretName=kwatch-config 2>&1)
grep -A1 -F "name: KWATCH_CRD_ENABLED" <<<"$OUT_CRD_SECRET" |
  grep -Fq 'value: "true"' || {
  echo "FAIL: configSecretName must keep the CRD overlay enabled"; exit 1;
}
OUT_CRD_OFF=$(helm template test-crd . --set configSecretName=kwatch-config \
  --set config.crd.enabled=false 2>&1)
grep -A1 -F "name: KWATCH_CRD_ENABLED" <<<"$OUT_CRD_OFF" |
  grep -Fq 'value: "false"' || {
  echo "FAIL: config.crd.enabled=false must reach kwatch"; exit 1;
}
echo "PASS: CRD overlay setting"

echo "=== evaluation without storage ==="
OUT_EPHEMERAL=$(helm template test-ephemeral . \
  --set persistence.emptyDir=true 2>&1)
for unwanted in "kind: PersistentVolumeClaim" "volumeClaimTemplates:" \
  "persistentVolumeClaimRetentionPolicy:" "persistentvolumeclaims\"]"; do
  if grep -Fq "$unwanted" <<<"$OUT_EPHEMERAL"; then
    echo "FAIL: emptyDir mode must not claim a volume: $unwanted"; exit 1;
  fi
done
grep -A1 -F "name: KWATCH_REPLICA_DISK_REPLACE" <<<"$OUT_EPHEMERAL" |
  grep -Fq 'value: "false"' || {
  echo "FAIL: emptyDir mode has no disk to replace"; exit 1;
}
grep -Fq "emptyDir:" <<<"$OUT_EPHEMERAL" || {
  echo "FAIL: emptyDir volume missing"; exit 1;
}
grep -Fq "sizeLimit: \"2Gi\"" <<<"$OUT_EPHEMERAL" || {
  echo "FAIL: emptyDir sizeLimit missing"; exit 1;
}
grep -Fq "name: KWATCH_VOLUME_LIMIT" <<<"$OUT_EPHEMERAL" || {
  echo "FAIL: emptyDir mode must export KWATCH_VOLUME_LIMIT"; exit 1;
}
if grep -Fq "KWATCH_VOLUME_LIMIT" <<<"$OUT1"; then
  echo "FAIL: PVC mode must not set KWATCH_VOLUME_LIMIT"; exit 1;
fi
if helm template test-two-volumes . --set persistence.emptyDir=true \
  --set persistence.existingClaim=state >/dev/null 2>&1; then
  echo "FAIL: emptyDir and existingClaim together must fail"; exit 1;
fi
echo "PASS: evaluation without storage"

echo "=== values schema ==="
for bad in "unknownTopLevel=1" "rbac.bogus=1" "watch.bogus=1" \
  "persistence.bogus=1" "networkPolicy.bogus=1" \
  "config.healthCheck.port=0" "config.healthCheck.port=70000" \
  "config.kubelet.bogus=1" "config.watch.bogus=1" \
  "config.resyncSeconds=5" "config.resyncSeconds=-3" \
  "config.app.logFormatter=xml" "config.heartbeatMonitor.interval=-1" \
  "config.heartbeatMonitor.interval=10" "config.state.maxSizeMiB=100" \
  "config.state.maxSizeMiB=16385" "config.app.environment=staging" \
  "config.activeProbeMonitor.intervalSeconds=0" \
  "config.activeProbeMonitor.bogus=1" \
  "config.activeProbeMonitor.http[0].expectedStatus=99" \
  "networkPolicy.apiServerPorts={}" "crd.bogus=1"; do
  if helm template test-schema . --set "$bad" >/dev/null 2>&1; then
    echo "FAIL: values schema accepted $bad"; exit 1;
  fi
done
helm template test-schema . --set config.kubelet.insecureSkipVerify=true \
  --set config.watch.secrets=true >/dev/null || {
  echo "FAIL: values schema rejects config.kubelet or config.watch"; exit 1;
}
for good in "config.resyncSeconds=0" "config.resyncSeconds=30" \
  "config.app.logFormatter=json" "config.app.caBundlePath=/etc/ca.pem" \
  "config.app.environment=non-production" \
  "config.app.insecureSkipTLSVerify=false" "config.heartbeatMonitor.interval=0" \
  "config.heartbeatMonitor.interval=30" "config.state.maxSizeMiB=0" \
  "config.state.maxSizeMiB=256" "config.state.maxSizeMiB=16384" \
  "config.activeProbeMonitor.autoServices=true" "crd.install=false"; do
  helm template test-schema . --set "$good" >/dev/null || {
    echo "FAIL: values schema rejects $good"; exit 1;
  }
done
echo "PASS: values schema"

echo "=== custom tolerations keep failover defaults ==="
OUT_TOL=$(helm template test-tol . \
  --set 'tolerations[0].key=dedicated' \
  --set 'tolerations[0].operator=Exists' 2>&1)
grep -Fq "key: dedicated" <<<"$OUT_TOL" || {
  echo "FAIL: custom toleration missing"; exit 1;
}
test "$(grep -c 'tolerationSeconds: 30' <<<"$OUT_TOL")" = 2 || {
  echo "FAIL: default failover tolerations dropped"; exit 1;
}
OUT_TOL_EFFECT=$(helm template test-tol-effect . \
  --set 'tolerations[0].key=node.kubernetes.io/not-ready' \
  --set 'tolerations[0].operator=Exists' \
  --set 'tolerations[0].effect=NoSchedule' 2>&1)
test "$(grep -c 'tolerationSeconds: 30' <<<"$OUT_TOL_EFFECT")" = 2 || {
  echo "FAIL: a NoSchedule toleration dropped the NoExecute default"; exit 1;
}
echo "PASS: custom tolerations"

echo "=== dashboard and network policy guards ==="
if helm template t . --set dashboard.enabled=true --set dashboard.port=9000 \
  --set config.healthCheck.port=9000 >/dev/null 2>&1; then
  echo "FAIL: equal dashboard and health ports must fail"; exit 1
fi
if helm template t . --set networkPolicy.enabled=true \
  --set networkPolicy.allowDefaults=false >/dev/null 2>&1; then
  echo "FAIL: deny-all network policy must fail"; exit 1
fi
helm template t . --set config.investigation.logs=false --set image.tag=123 \
  --set persistence.size=5 >/dev/null 2>&1 || {
  echo "FAIL: investigation.logs, numeric image.tag and size must pass"; exit 1
}
echo "PASS: dashboard and network policy guards"

echo "=== health port drives container and probe ports ==="
grep -Fq "containerPort: 8060" <<<"$OUT1" || {
  echo "FAIL: default health port is not 8060"; exit 1;
}
OUT_PORT=$(helm template test-port . --set config.healthCheck.port=9090 2>&1)
grep -Fq "containerPort: 9090" <<<"$OUT_PORT" || {
  echo "FAIL: container port does not follow config.healthCheck.port"; exit 1;
}
test "$(grep -c 'port: health' <<<"$OUT_PORT")" = 3 || {
  echo "FAIL: probes must use the named health port"; exit 1;
}
if helm template test-nohealth . \
  --set config.healthCheck.enabled=false >/dev/null 2>&1; then
  echo "FAIL: a disabled health check must fail rendering"; exit 1;
fi
echo "PASS: health port"

echo "=== resource defaults ==="
grep -Fq 'cpu: "1"' <<<"$OUT1" || {
  echo "FAIL: cpu limit must be 1"; exit 1;
}
echo "PASS: resource defaults"

echo "=== memory limit ==="
grep -Fq "memory: 768Mi" <<<"$OUT1" || {
  echo "FAIL: memory limit not 768Mi"; exit 1;
}
grep -Fq "name: KWATCH_MEMORY_LIMIT" <<<"$OUT1" || {
  echo "FAIL: memory limit is not passed to kwatch"; exit 1;
}
if grep -Fq "name: GOMEMLIMIT" <<<"$OUT1"; then
  echo "FAIL: GOMEMLIMIT must be derived (90%), not the full limit"; exit 1;
fi
echo "PASS: memory limit"

echo "=== sizing presets ==="
# Each preset's memory request and limit; KWATCH_MEMORY_LIMIT follows the
# limit, so the Go soft limit does too.
for preset in "small 128Mi 256Mi" "standard 512Mi 768Mi" \
  "large 768Mi 1280Mi"; do
  read -r name req lim <<<"$preset"
  RES=$(helm template test-profile . --set profile="$name" 2>&1 |
    grep -A6 -E '^          resources:$')
  grep -A2 -F "limits:" <<<"$RES" | grep -Fq "memory: $lim" || {
    echo "FAIL: profile $name memory limit is not $lim"; exit 1;
  }
  grep -A2 -F "requests:" <<<"$RES" | grep -Fq "memory: $req" || {
    echo "FAIL: profile $name memory request is not $req"; exit 1;
  }
done
echo "PASS: sizing presets"

echo "=== dashboard session lifetime bounds ==="
for bad in 5m 14m59s 168h1s; do
  if helm template test-life . --set dashboard.enabled=true \
    --set dashboard.sessionLifetime="$bad" >/dev/null 2>&1; then
    echo "FAIL: dashboard.sessionLifetime $bad accepted"; exit 1;
  fi
done
for good in 15m 1h30m 0.25h 168h; do
  helm template test-life . --set dashboard.enabled=true \
    --set dashboard.sessionLifetime="$good" >/dev/null || {
    echo "FAIL: dashboard.sessionLifetime $good refused"; exit 1;
  }
done
echo "PASS: dashboard session lifetime bounds"

echo "=== single sign-on session lifetime bounds ==="
# Within 15m..168h and no longer than dashboard.sessionLifetime (12h
# when empty), as kwatch checks at start. Arguments: the single sign-on
# lifetime, then dashboard.sessionLifetime when set.
sso_life() {
  helm template test-life . --set dashboard.enabled=true \
    --set dashboard.auth.sessionLifetime="$1" \
    ${2:+--set dashboard.sessionLifetime="$2"} >/dev/null 2>&1
}
for bad in "5m" "14m59s" "168h1s 168h" "13h" "1h30x" "3h 2h"; do
  # shellcheck disable=SC2086
  if sso_life $bad; then
    echo "FAIL: dashboard.auth.sessionLifetime $bad accepted"; exit 1;
  fi
done
for good in "15m" "1h30m" "12h" "168h 168h" "2h 24h"; do
  # shellcheck disable=SC2086
  sso_life $good || {
    echo "FAIL: dashboard.auth.sessionLifetime $good refused"; exit 1;
  }
done
echo "PASS: single sign-on session lifetime bounds"

echo "=== security context ==="
grep -Fq "runAsNonRoot" <<<"$OUT1" || {
  echo "FAIL: securityContext missing"; exit 1;
}
grep -Fq "allowPrivilegeEscalation: false" <<<"$OUT1" || {
  echo "FAIL: privilege escalation is not disabled"; exit 1;
}
grep -Fq "type: RuntimeDefault" <<<"$OUT1" || {
  echo "FAIL: seccomp profile missing"; exit 1;
}
if grep -Fq "configmap-manager" <<<"$OUT1"; then
  echo "FAIL: state lives on disk; no ConfigMap write access"; exit 1;
fi
grep -Fq 'apiGroups: ["coordination.k8s.io"]' <<<"$OUT1" || {
	echo "FAIL: Lease RBAC is missing"; exit 1;
}
grep -Fq 'resources: ["leases"]' <<<"$OUT1" || {
	echo "FAIL: Lease resource RBAC is missing"; exit 1;
}
grep -Fq 'value: "test1-kwatch-leader"' <<<"$OUT1" || {
	echo "FAIL: deterministic Lease identity is missing"; exit 1;
}
grep -Fq 'resourceNames: ["test1-kwatch-leader"]' <<<"$OUT1" || {
	echo "FAIL: Lease get/update must be limited to the Lease name"; exit 1;
}
if grep -A6 'kind: ServiceAccount' <<<"$OUT1" | grep -Fq "checksum/"; then
  echo "FAIL: the ServiceAccount must not carry a config checksum"; exit 1;
fi
echo "PASS: security context"

echo "=== network policy ==="
grep -Fq "kind: NetworkPolicy" <<<"$OUT1" || {
  echo "FAIL: network policy must be enabled by default"; exit 1;
}
OUT_NP_OFF=$(helm template test-off . --set networkPolicy.enabled=false 2>&1)
if grep -Fq "kind: NetworkPolicy" <<<"$OUT_NP_OFF"; then
  echo "FAIL: networkPolicy.enabled=false must opt out"; exit 1
fi
OUT_NP_XE=$(helm template test-xe . \
  --set-json 'networkPolicy.extraEgress=[{"ports":[{"protocol":"TCP","port":8443}]}]' \
  2>&1)
grep -Fq "port: 8443" <<<"$OUT_NP_XE" || {
  echo "FAIL: network policy ignores extraEgress"; exit 1;
}
OUT2=$(helm template test2 . --set networkPolicy.enabled=true 2>&1)
grep -Fq "kind: NetworkPolicy" <<<"$OUT2" || {
  echo "FAIL: enabled network policy was not rendered"; exit 1;
}
for want in "port: 8060" "port: 53" "port: 443" "port: 6443" \
  "port: 10250"; do
  grep -Fq "$want" <<<"$OUT2" || {
    echo "FAIL: network policy defaults miss $want"; exit 1;
  }
done
OUT_NP_CIDR=$(helm template test-np . --set networkPolicy.enabled=true \
  --set 'networkPolicy.kubeletCIDRs[0]=10.0.0.0/16' 2>&1)
grep -Fq "cidr: 10.0.0.0/16" <<<"$OUT_NP_CIDR" || {
  echo "FAIL: kubelet egress ignores kubeletCIDRs"; exit 1;
}
OUT_NP_EXTRA=$(helm template test-np . --set networkPolicy.enabled=true \
  --set 'networkPolicy.extraEgressPorts[0]=587' 2>&1)
grep -Fq "port: 587" <<<"$OUT_NP_EXTRA" || {
  echo "FAIL: network policy ignores extraEgressPorts"; exit 1;
}
# The port of app.proxyURL is open: the one it names, else its scheme's.
# A reference has no port the chart can read.
proxy_policy() {
  helm template test-np . --set networkPolicy.enabled=true \
    --set-string "config.app.proxyURL=$1" \
    --show-only templates/networkpolicy.yaml 2>&1
}
while read -r url want; do
  grep -A4 -F 'The proxy of app.proxyURL' <<<"$(proxy_policy "$url")" |
    grep -Eq "port: $want\$" || {
    echo "FAIL: egress to the proxy $url misses port $want"; exit 1;
  }
done <<'PROXIES'
http://proxy.example.com:3128 3128
http://proxy.example.com:3128/ 3128
http://[2001:db8::1]:8080 8080
http://proxy.example.com 80
https://proxy.example.com 443
socks5://proxy.example.com 1080
PROXIES
# shellcheck disable=SC2016 # the reference is literal
for url in '' '${file:/etc/kwatch/proxy}'; do
  OUT_NP_PROXY=$(proxy_policy "$url")
  if ! grep -Fq 'kind: NetworkPolicy' <<<"$OUT_NP_PROXY" ||
    grep -Fq 'The proxy of app.proxyURL' <<<"$OUT_NP_PROXY"; then
    echo "FAIL: no proxy egress rule expected with '$url'"; exit 1;
  fi
done
OUT_NP_PROXY=$(helm template test-np . --set networkPolicy.enabled=true \
  --set networkPolicy.proxyPort=3128 2>&1)
grep -Fq "port: 3128" <<<"$OUT_NP_PROXY" || {
  echo "FAIL: network policy ignores proxyPort"; exit 1;
}
if grep -Fq "port: 587" <<<"$OUT2"; then
  echo "FAIL: SMTP egress must not be open by default"; exit 1;
fi
# The health port is not open to every pod: only the release namespace and
# the peers in healthIngressFrom.
INGRESS_DEFAULT=$(sed -n '/^  ingress:/,/^  egress:/p' <<<"$OUT2")
grep -Fq "kubernetes.io/metadata.name: default" <<<"$INGRESS_DEFAULT" || {
  echo "FAIL: health ingress is not limited to the release namespace"; exit 1;
}
OUT_NP_FROM=$(helm template test-np . --set networkPolicy.enabled=true \
  --set 'networkPolicy.healthIngressFrom[0].podSelector.matchLabels.app=prom' \
  2>&1)
grep -Fq "app: prom" <<<"$OUT_NP_FROM" || {
  echo "FAIL: network policy ignores healthIngressFrom"; exit 1;
}
grep -Fq "port: 9153" <<<"$OUT2" || {
  echo "FAIL: network policy must open the DNS metrics port"; exit 1;
}
OUT_NP_NODNS=$(helm template test-np . --set networkPolicy.enabled=true \
  --set networkPolicy.dnsMetricsPort=0 2>&1)
if grep -Fq "port: 9153" <<<"$OUT_NP_NODNS"; then
  echo "FAIL: dnsMetricsPort=0 must omit the DNS metrics rule"; exit 1;
fi
if grep -Fq -- "- {}" <<<"$OUT2"; then
  echo "FAIL: all-egress rule must not be rendered by default"; exit 1;
fi
OUT_NP_ALL=$(helm template test-np . --set networkPolicy.enabled=true \
  --set networkPolicy.allowProbeEgressAll=true 2>&1)
grep -Fq -- "- {}" <<<"$OUT_NP_ALL" || {
  echo "FAIL: allowProbeEgressAll must render an all-egress rule"; exit 1;
}
grep -Fq -- "namespaceSelector: {}" <<<"$OUT2" || {
  echo "FAIL: in-cluster egress must render by default"; exit 1;
}
OUT_NP_NOCL=$(helm template test-np . --set networkPolicy.enabled=true \
  --set networkPolicy.allowClusterEgress=false 2>&1)
if grep -Fq -- "namespaceSelector: {}" <<<"$OUT_NP_NOCL"; then
  echo "FAIL: allowClusterEgress=false must omit the in-cluster rule"; exit 1;
fi
echo "PASS: network policy"

echo "=== rbac modes ==="
if grep -Fq 'resources: ["*"]' <<<"$OUT1"; then
  echo "FAIL: default rbac.mode must be least-privilege"; exit 1;
fi
OUT_FULL=$(helm template test-full . --set rbac.mode=full 2>&1)
grep -Fq 'resources: ["*"]' <<<"$OUT_FULL" || {
  echo "FAIL: rbac.mode=full must use wildcard list access"; exit 1;
}
OUT_LP=$(helm template test-lp . --set rbac.mode=least-privilege 2>&1)
if grep -Fq 'resources: ["*"]' <<<"$OUT_LP"; then
  echo "FAIL: least-privilege must not use wildcard resources"; exit 1;
fi
for kind in controllerrevisions clusterrolebindings customresourcedefinitions; do
  grep -Fq "$kind" <<<"$OUT_LP" || {
    echo "FAIL: least-privilege is missing $kind"; exit 1;
  }
done
if helm template test-bad . --set rbac.mode=bogus >/dev/null 2>&1; then
  echo "FAIL: invalid rbac.mode was accepted"; exit 1;
fi
for out in "$OUT1" "$OUT_FULL" "$OUT_LP"; do
  grep -Fq '"nodes/stats", "nodes/metrics"' <<<"$out" || {
    echo "FAIL: kubelet stats RBAC is missing"; exit 1;
  }
  if grep -Fq '"nodes/proxy"' <<<"$out"; then
    echo "FAIL: nodes/proxy must not be granted"; exit 1;
  fi
done
# ClusterRole and binding are cluster-scoped, so the namespace is part of
# their name: the same release name in two namespaces must not collide.
OUT_A=$(helm template same . --namespace team-a 2>&1)
OUT_B=$(helm template same . --namespace team-b 2>&1)
for pair in "team-a:$OUT_A" "team-b:$OUT_B"; do
  ns=${pair%%:*}
  out=${pair#*:}
  test "$(grep -c "name: same-kwatch-$ns\$" <<<"$out")" -ge 3 || {
    echo "FAIL: ClusterRole/Binding names must include $ns"; exit 1;
  }
done
grep -A8 'kind: ClusterRole$' <<<"$OUT_A" |
  grep -Fq 'app.kubernetes.io/instance: same' || {
  echo "FAIL: ClusterRole must carry the chart labels"; exit 1;
}
# Namespaced objects in kube-system and the PriorityClass are shared too.
OUT_PA=$(helm template same . --namespace team-a \
  --set priorityClass.create=true 2>&1)
OUT_PB=$(helm template same . --namespace team-b \
  --set priorityClass.create=true 2>&1)
for pair in "team-a:$OUT_PA" "team-b:$OUT_PB"; do
  ns=${pair%%:*}
  out=${pair#*:}
  for want in "name: same-kwatch-$ns-control-plane-leases" \
    "name: same-kwatch-$ns" "priorityClassName: \"same-kwatch-$ns\""; do
    grep -Fq "$want" <<<"$out" || {
      echo "FAIL: missing $want"; exit 1;
    }
  done
done
if grep -Fq 'name: same-control-plane-leases' <<<"$OUT_PA$OUT_PB"; then
  echo "FAIL: kube-system leases objects must include the namespace"; exit 1;
fi
echo "PASS: rbac modes"

echo "=== KwatchConfig RBAC is namespaced ==="
# The overlay is read from kwatch's own namespace, so list/watch on
# kwatchconfigs is a Role, never a ClusterRole rule, and only with the CRD
# overlay enabled.
if sed -n '/^kind: ClusterRole$/,/^---$/p' <<<"$OUT_LP" |
  grep -Fq kwatchconfigs; then
  echo "FAIL: ClusterRole must not grant kwatchconfigs"; exit 1;
fi
grep -Fq "name: test-lp-config-overlay" <<<"$OUT_LP" || {
  echo "FAIL: namespaced kwatchconfigs Role is missing"; exit 1;
}
OUT_NOCRD=$(helm template test-nocrd . --set rbac.mode=least-privilege \
  --set config.crd.enabled=false 2>&1)
if grep -Fq "config-overlay" <<<"$OUT_NOCRD"; then
  echo "FAIL: no kwatchconfigs access without the CRD overlay"; exit 1;
fi
echo "PASS: KwatchConfig RBAC"

echo "=== watch.secrets ==="
grep -Fq '"secrets"' <<<"$OUT_LP" || {
  echo "FAIL: Secrets are watched by default"; exit 1;
}
for mode in full least-privilege; do
  OUT_NS=$(helm template test-ns . --set rbac.mode="$mode" \
    --set watch.secrets=false 2>&1)
  # The digest key Role names its one Secret, so only the ClusterRole
  # list (which continues after "secrets") must lose it.
  if grep -Fq '"secrets",' <<<"$OUT_NS" ||
    grep -Fq 'resources: ["*"]' <<<"$OUT_NS"; then
    echo "FAIL: watch.secrets=false still grants Secrets ($mode)"; exit 1;
  fi
  grep -Fq 'name: KWATCH_WATCH_SECRETS' <<<"$OUT_NS" || {
    echo "FAIL: watch.secrets=false is not passed to kwatch"; exit 1;
  }
done
if grep -Fq 'name: KWATCH_WATCH_SECRETS' <<<"$OUT1"; then
  echo "FAIL: Secrets must be watched by default"; exit 1;
fi
echo "PASS: watch.secrets"

echo "=== watch.configmaps ==="
for mode in full least-privilege; do
  OUT_NC=$(helm template test-nc . --set rbac.mode="$mode" \
    --set watch.configmaps=false 2>&1)
  if grep -Fq '"configmaps"' <<<"$OUT_NC" ||
    grep -Fq 'resources: ["*"]' <<<"$OUT_NC"; then
    echo "FAIL: watch.configmaps=false still grants ConfigMaps ($mode)"; exit 1;
  fi
  grep -Fq 'name: KWATCH_WATCH_CONFIGMAPS' <<<"$OUT_NC" || {
    echo "FAIL: watch.configmaps=false is not passed to kwatch"; exit 1;
  }
done
grep -Fq '"configmaps"' <<<"$OUT1" || {
  echo "FAIL: ConfigMaps must be watched by default"; exit 1;
}
if grep -Fq 'name: KWATCH_WATCH_CONFIGMAPS' <<<"$OUT1"; then
  echo "FAIL: ConfigMaps must be watched by default"; exit 1;
fi
echo "PASS: watch.configmaps"

echo "=== digest key Secret ==="
OUT_DK=$(helm template test-dk . --namespace kwatch 2>&1)
for want in "name: kwatch-digest-key" "helm.sh/resource-policy: keep"; do
  grep -Fq "$want" <<<"$OUT_DK" || {
    echo "FAIL: digest key Secret is missing $want"; exit 1;
  }
done
ROLE_DK=$(sed -n '/^  name: test-dk-digest-key$/,/^---/p' <<<"$OUT_DK" | head -20)
if ! grep -Fq 'resourceNames: ["kwatch-digest-key"]' <<<"$ROLE_DK" ||
  ! grep -Fq 'verbs: ["get", "update"]' <<<"$ROLE_DK"; then
  echo "FAIL: digest key Role must be get/update on one name"; exit 1
fi
for want in "name: kwatch-state-key" 'resourceNames: ["kwatch-state-key"]'; do
  grep -Fq "$want" <<<"$OUT_DK" || {
    echo "FAIL: state key Secret or Role is missing $want"; exit 1;
  }
done
echo "PASS: digest key Secret"

# The chart template is deploy/crd.yaml wrapped in the crd.install guard.
sed '1d;$d' templates/kwatchconfig-crd.yaml | cmp -s ../crd.yaml - || {
  echo "FAIL: chart CRD is out of sync with deploy/crd.yaml"
  exit 1
}
echo "PASS: CRD is in sync"

grep -Fq "kind: CustomResourceDefinition" <<<"$OUT1" || {
  echo "FAIL: CRD is not rendered by the chart"
  exit 1
}
OUT_NOINSTALL=$(helm template test-crd . --set crd.install=false 2>&1)
if grep -Fq "kind: CustomResourceDefinition" <<<"$OUT_NOINSTALL"; then
  echo "FAIL: crd.install=false must not render the CRD"
  exit 1
fi
grep -Fq "name: test-crd-config-overlay" <<<"$OUT_NOINSTALL" || {
  echo "FAIL: crd.install=false must keep the overlay RBAC"
  exit 1
}
echo "PASS: CRD is rendered"

echo "=== CRD validation matches the binary ==="
grep -Fq 'self == 0 || self >= 30' ../crd.yaml || {
  echo "FAIL: CRD must validate resyncSeconds (0 or >= 30)"; exit 1;
}
grep -Fq -- '- json' ../crd.yaml || {
  echo "FAIL: CRD must restrict app.logFormatter"; exit 1;
}
grep -Fq -- '- non-production' ../crd.yaml || {
  echo "FAIL: CRD must restrict app.environment"; exit 1;
}
# A KwatchConfig must not disable or move the health server.
if grep -Fq 'healthCheck:' ../crd.yaml; then
  echo "FAIL: CRD must not offer healthCheck"; exit 1;
fi
echo "PASS: CRD validation"

echo "=== Secret access warning in NOTES.txt ==="
# helm template never prints NOTES, so render a copy as a manifest.
NOTES_DIR=$(mktemp -d)
trap 'rm -rf "$NOTES_DIR"' EXIT
cp -R . "$NOTES_DIR/chart"
{ printf 'notes: |\n  #\n'; sed 's/^/  /' templates/NOTES.txt; } \
  >"$NOTES_DIR/chart/templates/notes-test.yaml"
render_notes() {
  helm template test-notes "$NOTES_DIR/chart" \
    --show-only templates/notes-test.yaml "$@" 2>&1
}
OUT_NOTES=$(render_notes)
for want in "can read" "every Secret" "watch.secrets=false"; do
  if ! grep -Fq "$want" <<<"$OUT_NOTES"; then
    echo "FAIL: default install must warn that Secrets are readable"
    exit 1
  fi
done
grep -Fq "rbac.mode=least-privilege" <<<"$OUT_NOTES" || {
  echo "FAIL: warning must say how to restrict"; exit 1;
}
if grep -Fq "every Secret" <<<"$(render_notes --set watch.secrets=false)"; then
  echo "FAIL: watch.secrets=false must not warn about Secret access"; exit 1;
fi
# Least-privilege hides custom resources; say so, and say when rbac.mode=full
# is overridden by watch.secrets=false.
for want in "Custom" "not watched" "permission_denied" "rbac.mode=full"; do
  grep -Fq "$want" <<<"$OUT_NOTES" || {
    echo "FAIL: the default install must say custom resources are not watched ($want)"; exit 1;
  }
done
if grep -Fq "permission_denied" <<<"$(render_notes --set rbac.mode=full)"; then
  echo "FAIL: rbac.mode=full must not say custom resources are hidden"; exit 1;
fi
OUT_FULL_NS=$(render_notes --set rbac.mode=full --set watch.secrets=false)
grep -Fq "rbac.mode=full is not in effect" <<<"$OUT_FULL_NS" || {
  echo "FAIL: full with watch.secrets=false must say it is least-privilege"; exit 1;
}
# Providers need a Secret: without configSecretName none is configured.
grep -Fq "No alert destination is configured" <<<"$OUT_NOTES" || {
  echo "FAIL: an install with no providers must say so"; exit 1;
}
if grep -Fq "No alert destination" <<<"$(render_notes --set configSecretName=kwatch-config)"; then
  echo "FAIL: configSecretName holds the providers; do not warn"; exit 1;
fi
echo "PASS: Secret access warning"

echo "=== license ==="
# The key reaches the pod from an optional Secret.
grep -A6 -F "name: KWATCH_LICENSE_KEY" <<<"$OUT1" |
  grep -Fq "optional: true" || {
  echo "FAIL: KWATCH_LICENSE_KEY must be an optional secretKeyRef"; exit 1;
}
grep -A4 -F "name: KWATCH_LICENSE_KEY" <<<"$OUT1" |
  grep -Fq "name: test1-license" || {
  echo "FAIL: the default license Secret is <release>-license"; exit 1;
}
if OUT_NO_KEY=$(no_key template test1 . -n monitoring 2>&1); then
  echo "FAIL: the chart must not render without a license"; exit 1;
fi
for want in "needs a license key" "https://app.kwatch.dev" \
  "kubectl create secret generic kwatch-license -n monitoring" \
  "license.existingSecret=kwatch-license"; do
  grep -Fq -- "$want" <<<"$OUT_NO_KEY" || {
    echo "FAIL: the missing license text lacks: $want"; exit 1;
  }
done
OUT_LIC=$(helm template test-lic . --set license.key=KW1-test 2>&1)
grep -Fq 'license-key: "KW1-test"' <<<"$OUT_LIC" || {
  echo "FAIL: license.key must create <release>-license"; exit 1;
}
OUT_LIC_EX=$(helm template test-lic . --set license.key=KW1-test \
  --set license.existingSecret=my-license 2>&1)
grep -A4 -F "name: KWATCH_LICENSE_KEY" <<<"$OUT_LIC_EX" |
  grep -Fq "name: my-license" || {
  echo "FAIL: license.existingSecret must be referenced"; exit 1;
}
if grep -Fq 'license-key: "KW1-test"' <<<"$OUT_LIC_EX"; then
  echo "FAIL: existingSecret wins over license.key"; exit 1;
fi
# One get/update rule on a single name and no create, in every rbac.mode
# and with Secret watching on or off.
for mode in full least-privilege; do
  for secrets in true false; do
    OUT_LR=$(helm template test-lic . --set license.key=KW1-test \
      --set rbac.mode="$mode" \
      --set watch.secrets="$secrets" --show-only templates/rbac.yaml 2>&1)
    ROLE=$(awk -v RS='\n---\n' '/kind: Role\n/ && /name: test-lic-license\n/' \
      <<<"$OUT_LR")
    [ -n "$ROLE" ] || {
      echo "FAIL: license Role missing ($mode, secrets=$secrets)"; exit 1;
    }
    if ! { [ "$(grep -c 'resourceNames:' <<<"$ROLE")" = 1 ] &&
      [ "$(grep -c -- '- kwatch-license-instance' <<<"$ROLE")" = 1 ] &&
      [ "$(grep -c -- '- get' <<<"$ROLE")" = 1 ] &&
      [ "$(grep -c -- '- update' <<<"$ROLE")" = 1 ] &&
      ! grep -Eq -- '- (create|delete|list|watch|patch|"\*")' <<<"$ROLE"; }; then
      echo "FAIL: license Role must be get/update on one name only ($mode, secrets=$secrets)"; exit 1
    fi
  done
done
# The instance Secret ships empty, kept on uninstall and without data, so
# Helm's three-way merge leaves kwatch's key alone.
for set_args in "--set license.key=KW1-test" \
  "--set license.existingSecret=my-license" \
  "--set license.instanceSecret=true"; do
  # shellcheck disable=SC2086
  OUT_IS=$(helm template test-lic . $set_args \
    --show-only templates/license-instance-secret.yaml 2>&1)
  if ! { grep -Fq "name: kwatch-license-instance" <<<"$OUT_IS" &&
    grep -Fq "type: Opaque" <<<"$OUT_IS" &&
    grep -Fq "helm.sh/resource-policy: keep" <<<"$OUT_IS" &&
    ! grep -Eq '^(data|stringData):' <<<"$OUT_IS"; }; then
    echo "FAIL: instance Secret must be empty, Opaque and kept ($set_args)"; exit 1
  fi
  # shellcheck disable=SC2086
  OUT_ROLE=$(helm template test-lic . $set_args --show-only templates/rbac.yaml 2>&1)
  grep -Fq "name: test-lic-license" <<<"$OUT_ROLE" || {
    echo "FAIL: license Role missing ($set_args)"; exit 1;
  }
done
# An existing license Secret rolls the pod when its content changes; an
# offline render hashes the name, and the key is read once at start.
OUT_ROLL=$(helm template test-lic . --set license.existingSecret=my-license 2>&1)
grep -Fq "checksum/license-secret:" <<<"$OUT_ROLL" || {
  echo "FAIL: existingSecret must set a checksum annotation"; exit 1;
}
# External HTTPS (api.kwatch.dev, api.github.com, providers) is always open,
# licensed or not, even when apiServerPorts omits 443.
OUT_NNP=$(helm template test-lnp . --set networkPolicy.enabled=true \
  --set 'networkPolicy.apiServerPorts={6443}' 2>&1)
if ! grep -A7 -F "External HTTPS" <<<"$OUT_NNP" | grep -Fq "port: 443"; then
  echo "FAIL: networkPolicy must always allow external HTTPS egress"; exit 1
fi
if helm template test-lic . --set license.bogus=1 >/dev/null 2>&1; then
  echo "FAIL: license.bogus must be rejected by the schema"; exit 1;
fi
echo "PASS: license"

echo "=== license check ==="
check_of() {
  helm template test-chk . -n monitoring \
    --show-only templates/license-check.yaml "$@" 2>&1
}
OUT_CHK=$(check_of --set license.key=KW1-test)
if [ "$(grep -c 'helm.sh/hook: pre-install,pre-upgrade' <<<"$OUT_CHK")" != 5 ] ||
  [ "$(grep -c '^kind: ' <<<"$OUT_CHK")" != 5 ]; then
  echo "FAIL: every object of the check must be a hook"; exit 1
fi
for want in 'args: \["license", "check"\]' 'resourceNames: \["kube-system"\]' \
  'verbs: \["get"\]' 'secretName: test-chk-license-check' \
  'name: KWATCH_LICENSE_KEY_FILE' 'readOnlyRootFilesystem: true'; do
  grep -Eq "$want" <<<"$OUT_CHK" || {
    echo "FAIL: the license check lacks $want"; exit 1;
  }
done
if grep -E 'args:|KW1-' <<<"$OUT_CHK" | grep -v 'license-key: "KW1-test"' |
  grep -Fq KW1-; then
  echo "FAIL: the key may only be in the check's Secret"; exit 1
fi
OUT_CHK=$(check_of --set license.existingSecret=my-license)
if grep -Fq 'kind: Secret' <<<"$OUT_CHK" ||
  ! grep -Fq 'secretName: my-license' <<<"$OUT_CHK"; then
  echo "FAIL: the check must read the existing Secret"; exit 1
fi
OUT_CHK=$(check_of --set license.key=KW1-test \
  --set config.app.proxyURL=http://proxy.example.com:3128 \
  --set 'license.check.env[0].name=EXTRA' \
  --set 'license.check.env[0].value=yes')
# shellcheck disable=SC2016 # Kubernetes expands $(...), not the shell
for want in 'value: "http://proxy.example.com:3128"' \
  '$(KUBERNETES_SERVICE_HOST)' 'name: EXTRA'; do
  grep -Fq "$want" <<<"$OUT_CHK" || {
    echo "FAIL: the check's environment lacks $want"; exit 1;
  }
done
for off in "license.key=KW1-test,license.check.enabled=false" \
  "license.instanceSecret=true"; do
  if grep -Fq license-check <<<"$(helm template test-chk . --set "$off" 2>&1)"
  then
    echo "FAIL: no license check expected with $off"; exit 1
  fi
done
echo "PASS: license check"

echo "=== pod scheduling and volumes ==="
OUT_POD=$(helm template test-pod . --set priorityClassName=kwatch-critical \
  --set 'imagePullSecrets[0].name=regcred' \
  --set 'extraVolumes[0].name=ca' --set 'extraVolumes[0].secret.secretName=ca' \
  --set 'extraVolumeMounts[0].name=ca' \
  --set 'extraVolumeMounts[0].mountPath=/etc/ca' 2>&1)
grep -Fq 'priorityClassName: "kwatch-critical"' <<<"$OUT_POD" || {
  echo "FAIL: priorityClassName must reach the pod"; exit 1;
}
grep -A1 -F "imagePullSecrets:" <<<"$OUT_POD" | grep -Fq "name: regcred" || {
  echo "FAIL: imagePullSecrets must reach the pod"; exit 1;
}
for want in "mountPath: /etc/ca" "secretName: ca"; do
  if ! grep -Fq "$want" <<<"$OUT_POD"; then
    echo "FAIL: extra volumes and mounts must reach the pod"; exit 1
  fi
done
if grep -Fq "priorityClassName" <<<"$OUT1" ||
  grep -Fq "imagePullSecrets" <<<"$OUT1"; then
  echo "FAIL: scheduling extras must be absent by default"; exit 1
fi
if helm template test-pod . --set 'extraVolumes[0].name=data' \
  --set 'extraVolumes[0].emptyDir={}' >/dev/null 2>&1; then
  echo "FAIL: extraVolumes must not reuse a chart volume name"; exit 1
fi
echo "PASS: pod scheduling and volumes"

echo "=== optional PriorityClass ==="
OUT_PC=$(helm template test-pc . --set priorityClass.create=true 2>&1)
grep -Fq "kind: PriorityClass" <<<"$OUT_PC" || {
  echo "FAIL: priorityClass.create must render a PriorityClass"; exit 1;
}
grep -Fq "value: 1000000" <<<"$OUT_PC" || {
  echo "FAIL: PriorityClass must carry the default value"; exit 1;
}
grep -Fq 'priorityClassName: "test-pc-kwatch"' <<<"$OUT_PC" ||
  grep -Eq 'priorityClassName: "test-pc' <<<"$OUT_PC" || {
  echo "FAIL: the pod must use the created class"; exit 1;
}
OUT_PC2=$(helm template test-pc . --set priorityClass.create=true \
  --set priorityClass.name=mine 2>&1)
grep -Fq 'priorityClassName: "mine"' <<<"$OUT_PC2" || {
  echo "FAIL: priorityClass.name must name the class and the pod"; exit 1;
}
OUT_PC3=$(helm template test-pc . --set priorityClass.create=true \
  --set priorityClassName=other 2>&1)
grep -Fq 'priorityClassName: "other"' <<<"$OUT_PC3" || {
  echo "FAIL: an explicit priorityClassName must win"; exit 1;
}
if grep -Fq "kind: PriorityClass" <<<"$OUT1"; then
  echo "FAIL: no PriorityClass by default"; exit 1
fi
if helm template test-pc . --set priorityClass.create=true \
  --set priorityClass.value=2000000000 >/dev/null 2>&1; then
  echo "FAIL: a value above 1000000000 must be rejected"; exit 1
fi
echo "PASS: optional PriorityClass"

echo "=== 0.10.5 values file ==="
# A values file from the 0.10.5 chart (verbatim, with its empty config:
# and the removed service: block) must still render for helm upgrade.
OUT_OLD=$(helm template test-old . -f testdata/values-0.10.5.yaml 2>&1) || {
  echo "FAIL: 0.10.5 values file must render: $OUT_OLD"; exit 1;
}
# The StatefulSet's headless Service is the only Service.
SERVICES=$(awk '/^kind: Service$/ {s=1; next} s && /^  name:/ {print $2; s=0}' \
  <<<"$OUT_OLD")
if [ "$SERVICES" != "test-old-kwatch-replicas" ]; then
  echo "FAIL: the deprecated service block must be ignored ($SERVICES)"; exit 1;
fi
if helm template test-old . --set bogusTopLevel=1 >/dev/null 2>&1; then
  echo "FAIL: unknown top-level keys must still be rejected"; exit 1;
fi
echo "PASS: 0.10.5 values file"

echo "=== dashboard ==="
for kind in "kind: Ingress" "port: 8061"; do
  if grep -Fq "$kind" <<<"$OUT1"; then
    echo "FAIL: the dashboard must be off by default ($kind)"; exit 1
  fi
done
# The env is always set, so the chart wins over the config file both ways.
grep -A1 'name: KWATCH_DASHBOARD_ENABLED' <<<"$OUT1" | grep -Fq 'value: "false"' || {
  echo "FAIL: KWATCH_DASHBOARD_ENABLED must be false by default"; exit 1
}
OUT_DASH=$(helm template kwatch . --set dashboard.enabled=true 2>&1)
for want in 'name: KWATCH_DASHBOARD_SECRET' 'value: "kwatch-dashboard"' \
  'name: KWATCH_DASHBOARD_TRUSTED_PROXIES' 'name: KWATCH_DEPLOYMENT_NAME' \
  'name: kwatch-dashboard-credentials' 'resourceNames: ["kwatch-dashboard"]' \
  'verbs: ["get", "update"]'; do
  grep -Fq -- "$want" <<<"$OUT_DASH" || {
    echo "FAIL: dashboard render lacks $want"; exit 1;
  }
done
if grep -Fq "kind: Ingress" <<<"$OUT_DASH"; then
  echo "FAIL: local mode must not render an Ingress"; exit 1
fi
# The Secret ships empty: no password or token in any render, and two
# renders (and a GitOps controller's) are byte for byte the same.
if grep -Eq '^  (password|token): ' <<<"$OUT_DASH"; then
  echo "FAIL: the dashboard Secret must ship without credentials"; exit 1
fi
grep -Eq 'name: KWATCH_DASHBOARD_(PASSWORD|TOKEN)' <<<"$OUT_DASH" && {
  echo "FAIL: chart-managed credentials must not use env refs"; exit 1
}
OUT_DASH2=$(helm template kwatch . --set dashboard.enabled=true 2>&1)
[ "$OUT_DASH" = "$OUT_DASH2" ] || {
  echo "FAIL: two renders of the dashboard differ"; exit 1
}
# expose_ok renders with dashboard.enabled and the given flags and checks
# every following string is present; expose_fail checks the render fails
# and names the given text.
expose_ok() {
  local label=$1; shift
  local args=()
  while [ "$1" != "--" ]; do args+=("$1"); shift; done; shift
  local out
  out=$(helm template kwatch . --set dashboard.enabled=true "${args[@]}" \
    2>&1) || { echo "FAIL: $label must render: $out"; exit 1; }
  for want in "$@"; do
    grep -Fq -- "$want" <<<"$out" || {
      echo "FAIL: $label lacks $want"; exit 1;
    }
  done
}
expose_fail() {
  local label=$1 want=$2; shift 2
  local out
  if out=$(helm template kwatch . --set dashboard.enabled=true "$@" 2>&1)
  then
    echo "FAIL: $label must not render"; exit 1
  fi
  grep -Fq -- "$want" <<<"$out" || {
    echo "FAIL: $label: message lacks '$want': $out"; exit 1;
  }
}
expose_ok "behind a proxy" \
  --set 'dashboard.trustedProxies[0]=10.0.0.0/8' \
  --set 'dashboard.trustedProxies[1]=192.168.0.7' -- \
  'name: KWATCH_DASHBOARD_TRUSTED_PROXIES' \
  'value: "10.0.0.0/8,192.168.0.7"' "type: ClusterIP"
expose_ok "own TLS" \
  --set dashboard.tls.secretName=kwatch-tls -- \
  "name: KWATCH_DASHBOARD_TLS_CERT" "secretName: kwatch-tls" \
  "mountPath: /etc/kwatch/dashboard-tls"
expose_ok "networkPolicyFrom" --set networkPolicy.enabled=true \
  --set 'dashboard.networkPolicyFrom[0].ipBlock.cidr=10.0.0.0/8' -- \
  "cidr: 10.0.0.0/8" "port: 8061"
for kind in "kind: Ingress" "kind: HTTPRoute" "kind: Route" \
  "kind: VirtualService" "type: LoadBalancer" "type: NodePort"; do
  if grep -Fq "$kind" <<<"$(helm template kwatch . \
    --set dashboard.enabled=true)"; then
    echo "FAIL: the chart must not expose the dashboard ($kind)"; exit 1
  fi
done
OUT_EXIST=$(helm template kwatch . --set dashboard.enabled=true \
  --set dashboard.existingSecret=mine 2>&1)
if grep -Fq "kind: Secret" <<<"$(sed -n '/dashboard-secret.yaml/,/^---/p' <<<"$OUT_EXIST")"; then
  echo "FAIL: existingSecret must not render a dashboard Secret"; exit 1
fi
grep -Fq "name: kwatch-dashboard-credentials" <<<"$OUT_EXIST" && {
  echo "FAIL: existingSecret must not grant access to a chart Secret"; exit 1
}
grep -Fq "name: mine" <<<"$OUT_EXIST" || {
  echo "FAIL: existingSecret must feed the dashboard env"; exit 1;
}
OUT_PROXY=$(helm template kwatch . --set dashboard.enabled=true \
  --set 'dashboard.trustedProxies[0]=10.0.0.1' \
  --set dashboard.auth.proxy.enabled=true \
  --set dashboard.auth.proxy.mode=header \
  --set dashboard.auth.proxy.existingSecret=proxy-sec 2>&1)
# shellcheck disable=SC2016 # ${file:...} is the literal kwatch config reference
for want in 'secretName: proxy-sec' 'path: proxy-secret' \
  'mountPath: /var/run/secrets/kwatch-dashboard-proxy' \
  'secret: ${file:/var/run/secrets/kwatch-dashboard-proxy/proxy-secret}'; do
  grep -Fq -- "$want" <<<"$OUT_PROXY" || {
    echo "FAIL: proxy secret render lacks $want"; exit 1;
  }
done
grep -Fq 'existingSecret: proxy-sec' <<<"$OUT_PROXY" && {
  echo "FAIL: proxy existingSecret must not reach the config"; exit 1
}
echo "PASS: dashboard"

echo "=== observability ==="
if helm template kwatch . | grep -q 'observability'; then
  echo "FAIL: observability must be absent by default"; exit 1
fi
OUT_OBS=$(helm template kwatch . \
  --set observability.metrics.url=http://prom.monitoring.svc:9090 \
  --set observability.metrics.existingSecret=prom-token \
  --set observability.logs.url=http://loki.monitoring.svc:3100 2>&1)
for want in 'observability:' 'url: http://prom.monitoring.svc:9090' \
  'tokenFile: /var/run/secrets/kwatch-observability/metrics-token' \
  'name: prom-token' 'path: metrics-token' \
  'mountPath: /var/run/secrets/kwatch-observability'; do
  grep -qF -- "$want" <<<"$OUT_OBS" || {
    echo "FAIL: observability render lacks $want"; exit 1;
  }
done
if grep -q 'existingSecret\|secretKey:' <<<"$OUT_OBS"; then
  echo "FAIL: chart-only keys leaked into the kwatch config"; exit 1
fi
echo "PASS: observability"

echo "=== every rendered object has one kind ==="
# A missing "---" merges two objects into one, which still renders as valid
# YAML but fails server-side apply (for example a Role with roleRef).
BAD=$(awk '
  /^---/ { kinds=0; next }
  /^kind: / { kinds++; if (kinds > 1) print $2 }
' <<<"$OUT1")
[ -z "$BAD" ] || {
  echo "FAIL: objects merged by a missing --- (second kind: $BAD)"; exit 1;
}

echo "=== replicas ==="
render() { helm template kwatch . -n kwatch "$@" 2>&1; }
# Fields that need Kubernetes 1.27 are left out before it; the ordinal
# variable is always there (kwatch falls back to the pod name before 1.28).
OLD_KUBE=$(render --kube-version 1.26.0)
NEW_KUBE=$(render --kube-version 1.30.0)
for field in persistentVolumeClaimRetentionPolicy unhealthyPodEvictionPolicy; do
  if grep -Fq "$field" <<<"$OLD_KUBE"; then
    echo "FAIL: $field must not render before Kubernetes 1.27"; exit 1
  fi
  grep -Fq "$field" <<<"$NEW_KUBE" || {
    echo "FAIL: $field must render from Kubernetes 1.27"; exit 1
  }
done
for out in "$OLD_KUBE" "$NEW_KUBE"; do
  grep -Fq "apps.kubernetes.io/pod-index" <<<"$out" || {
    echo "FAIL: KWATCH_POD_INDEX must always be passed"; exit 1
  }
done
# Two or more pods: the PDB moves one at a time, so the autoscaler hint
# goes away.
THREE=$(render --set replicas=3)
grep -Eq '^  replicas: 3$' <<<"$THREE" || {
  echo "FAIL: replicas=3 must reach the StatefulSet"; exit 1
}
if grep -Fq safe-to-evict <<<"$THREE"; then
  echo "FAIL: safe-to-evict must go with two or more replicas"; exit 1
fi
if grep -Eq '^  replicas:' <<<"$(render --set replicas=null)"; then
  echo "FAIL: replicas=null must leave the count to kubectl scale"; exit 1
fi
# v2 values keep working: one pod plus the standbys, and the old port and
# handover time.
grep -Eq '^  replicas: 2$' <<<"$(render --set standby.replicas=1)" || {
  echo "FAIL: standby.replicas=1 must mean two pods"; exit 1
}
grep -Eq '^  replicas: 4$' <<<"$(render --set standby.replicas=1 \
  --set replicas=4)" || {
  echo "FAIL: the larger of replicas and standby.replicas+1 must win"; exit 1
}
OLD_KEYS=$(render --set standby.port=9000 --set standby.handoverSeconds=30)
for want in "containerPort: 9000" 'value: "9000"' "port: 9000" \
  "terminationGracePeriodSeconds: 90"; do
  grep -Fq "$want" <<<"$OLD_KEYS" || {
    echo "FAIL: standby.port and standby.handoverSeconds lack: $want"; exit 1
  }
done
grep -A1 -F "name: KWATCH_STOP_WAIT_SECONDS" <<<"$OLD_KEYS" |
  grep -Fq 'value: "30"' || {
  echo "FAIL: standby.handoverSeconds must reach kwatch"; exit 1
}
grep -Fq "DEPRECATED: standby.*" <<<"$(render_notes --set standby.replicas=1)" || {
  echo "FAIL: standby.* must print a deprecation note"; exit 1
}
# One existing claim fits one pod only.
OUT_CLAIM=$(render --set persistence.existingClaim=state)
grep -Fq "claimName: state" <<<"$OUT_CLAIM" || {
  echo "FAIL: existingClaim must be mounted"; exit 1
}
if grep -Fq volumeClaimTemplates <<<"$OUT_CLAIM"; then
  echo "FAIL: existingClaim must not add claim templates"; exit 1
fi
if render --set persistence.existingClaim=state --set replicas=2 >/dev/null
then
  echo "FAIL: existingClaim with two replicas must fail"; exit 1
fi
# The repairs and the role label can be turned off one by one.
if grep -Fq '"patch"' <<<"$(render --set replica.roleLabel=false)"; then
  echo "FAIL: replica.roleLabel=false must drop the pod patch grant"; exit 1
fi
if grep -Fq replica-disks <<<"$(render \
  --set replica.replaceStuckDisks.enabled=false)"; then
  echo "FAIL: no repairs, no repair Role"; exit 1
fi
OUT_FORCE=$(render --set replica.replaceStuckDisks.enabled=false \
  --set replica.forceDeleteStuck.enabled=true)
if ! grep -Fq replica-disks <<<"$OUT_FORCE" ||
  grep -Fq 'persistentvolumeclaims"]' <<<"$OUT_FORCE"; then
  echo "FAIL: force delete alone must grant pod delete only"; exit 1
fi
grep -A2 -F "kwatch.dev/role" <<<"$(render --set dashboard.enabled=true \
  --set dashboard.service.leaderOnly=true)" | grep -Fq leader || {
  echo "FAIL: dashboard.service.leaderOnly must select the leader"; exit 1
}
# The migration seat: the v2.0 Deployment in replica mode on its claim.
OUT_SEAT=$(render --set migration.legacyDeployment=true)
for want in "kind: Deployment" "claimName: kwatch-data" "type: Recreate" \
  "helm.sh/resource-policy: keep" 'name: KWATCH_STANDBY' \
  "kind: StatefulSet"; do
  grep -Fq "$want" <<<"$OUT_SEAT" || {
    echo "FAIL: migration.legacyDeployment=true lacks: $want"; exit 1
  }
done
if grep -Fq "kind: Deployment" <<<"$OUT1"; then
  echo "FAIL: no migration seat without a v2.0 Deployment"; exit 1
fi
if render --set migration.legacyDeployment=true \
  --set persistence.emptyDir=true >/dev/null; then
  echo "FAIL: the seat needs the v2.0 claim"; exit 1
fi
# helm upgrade --reuse-values from 2.0.0 keeps the 2.0.0 values only
# (testdata/values-2.0.0.yaml is that chart's values.yaml, verbatim).
REUSE_DIR=$(mktemp -d)
trap 'rm -rf "$NOTES_DIR" "$REUSE_DIR"' EXIT
cp -R . "$REUSE_DIR/chart"
cp testdata/values-2.0.0.yaml "$REUSE_DIR/chart/values.yaml"
for extra in "" "--set standby.replicas=1"; do
  # shellcheck disable=SC2086
  OUT_REUSE=$(helm template kwatch "$REUSE_DIR/chart" -n kwatch $extra 2>&1) || {
    echo "FAIL: 2.0.0 values must render ($extra): $OUT_REUSE"; exit 1
  }
  grep -Fq "kind: StatefulSet" <<<"$OUT_REUSE" || {
    echo "FAIL: 2.0.0 values must render the StatefulSet"; exit 1
  }
done
grep -Eq '^  replicas: 2$' <<<"$OUT_REUSE" || {
  echo "FAIL: 2.0.0 values with standby.replicas=1 must mean two pods"; exit 1
}
for out in "$THREE" "$OUT_SEAT"; do
  BAD=$(awk '
    /^---/ { kinds=0; next }
    /^kind: / { kinds++; if (kinds > 1) print $2 }
  ' <<<"$out")
  [ -z "$BAD" ] || {
    echo "FAIL: replica objects merged by a missing --- ($BAD)"; exit 1;
  }
done
echo "PASS: replicas"

echo "All helm template tests passed."
