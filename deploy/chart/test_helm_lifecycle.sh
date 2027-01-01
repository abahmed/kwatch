#!/usr/bin/env bash
set -euo pipefail

# Requires a disposable Kubernetes cluster, kubectl, and Helm. This verifies
# the behavior that helm template cannot: CRD upgrade and uninstall retention.
release="kwatch-lifecycle"
namespace="kwatch-lifecycle"
second_release="kwatch-lifecycle-b"
second_namespace="kwatch-lifecycle-b"
tmp_chart="$(mktemp -d)"

# Refuse to run against anything but a kind cluster, before anything is
# created and before the EXIT trap can delete things.
root_dir="$(cd "$(dirname "$0")/../.." && pwd)"
# shellcheck source=scripts/require-kind-context.sh
. "$root_dir/scripts/require-kind-context.sh"
# No argument: any kind-* context is accepted.
require_kind_context "" || exit 2

cleanup() {
  helm uninstall "$release" --namespace "$namespace" >/dev/null 2>&1 || true
  helm uninstall "$second_release" --namespace "$second_namespace" \
    >/dev/null 2>&1 || true
  kubectl delete namespace "$namespace" --ignore-not-found >/dev/null 2>&1 || true
  kubectl delete namespace "$second_namespace" --ignore-not-found \
    >/dev/null 2>&1 || true
  rm -rf "$tmp_chart"
}
trap cleanup EXIT

helm install "$release" deploy/chart \
  --namespace "$namespace" \
  --create-namespace \
  --set image.tag=ci \
  --set license.instanceSecret=true \
  --set dashboard.enabled=true \
  --wait=false

# The dashboard password and token must survive an upgrade (lookup).
dashboard_secret() {
  kubectl get secret "$release-dashboard" --namespace "$namespace" \
    -o jsonpath='{.data.password}{"/"}{.data.token}'
}
dashboard_before="$(dashboard_secret)"
test -n "$dashboard_before"

kubectl apply -f - <<'EOF'
apiVersion: kwatch.abahmed.dev/v1beta1
kind: KwatchConfig
metadata:
  name: lifecycle-check
  namespace: kwatch-lifecycle
spec:
  # Any field the CRD schema defines; unknown fields would be pruned.
  reasons: ["CrashLoopBackOff"]
EOF

cp -R deploy/chart "$tmp_chart/chart"
# Portable edit (BSD and GNU sed differ on -i): write a new file, then move.
crd_template="$tmp_chart/chart/templates/kwatchconfig-crd.yaml"
awk '{ print } /helm.sh\/resource-policy: keep/ { print "    lifecycle-test: upgraded" }' \
  "$crd_template" >"$crd_template.new"
mv "$crd_template.new" "$crd_template"

helm upgrade "$release" "$tmp_chart/chart" --namespace "$namespace" \
  --set image.tag=ci --set license.instanceSecret=true \
  --set dashboard.enabled=true --wait=false
test "$(dashboard_secret)" = "$dashboard_before" || {
  echo "FAIL: helm upgrade replaced the dashboard password or token"
  exit 1
}

test "$(kubectl get crd kwatchconfigs.kwatch.abahmed.dev -o jsonpath='{.metadata.annotations.lifecycle-test}')" = upgraded
kubectl get kwatchconfig lifecycle-check --namespace "$namespace" >/dev/null

# A second release elsewhere must install while the first owns the shared
# CRD, and must leave it alone (crd.install lookup guard).
helm install "$second_release" deploy/chart \
  --namespace "$second_namespace" \
  --create-namespace \
  --set image.tag=ci \
  --set license.instanceSecret=true \
  --wait=false
test "$(kubectl get crd kwatchconfigs.kwatch.abahmed.dev \
  -o jsonpath='{.metadata.annotations.meta\.helm\.sh/release-name}')" = "$release"
helm uninstall "$second_release" --namespace "$second_namespace" >/dev/null

# Stand in for the key kwatch writes into its pre-created state key Secret,
# so the reinstall checks below can see whether it survives.
kubectl patch secret kwatch-state-key --namespace "$namespace" \
  --type merge -p '{"stringData":{"state-key":"lifecycle-key"}}' >/dev/null
state_key() {
  kubectl get secret kwatch-state-key --namespace "$namespace" \
    -o jsonpath='{.data.state-key}'
}
key_before="$(state_key)"
test -n "$key_before"

# Each pod's claim holds a copy of the state and goes with the StatefulSet
# (persistentVolumeClaimRetentionPolicy whenDeleted: Delete).
claim="data-$release-0"
for _ in $(seq 1 30); do
  kubectl get pvc "$claim" --namespace "$namespace" >/dev/null 2>&1 && break
  sleep 2
done
kubectl get pvc "$claim" --namespace "$namespace" >/dev/null

helm uninstall "$release" --namespace "$namespace" >/dev/null
kubectl get crd kwatchconfigs.kwatch.abahmed.dev >/dev/null
kubectl get kwatchconfig lifecycle-check --namespace "$namespace" >/dev/null
for _ in $(seq 1 90); do
  kubectl get pvc "$claim" --namespace "$namespace" >/dev/null 2>&1 || break
  sleep 2
done
if kubectl get pvc "$claim" --namespace "$namespace" >/dev/null 2>&1; then
  echo "FAIL: uninstall kept the claim $claim"; exit 1
fi

# The key Secrets are kept on uninstall, with their key.
for s in kwatch-digest-key kwatch-state-key; do
  kubectl get secret "$s" --namespace "$namespace" >/dev/null
done
test "$(state_key)" = "$key_before" || {
  echo "FAIL: uninstall lost the state key"; exit 1;
}

install_args=(--namespace "$namespace" --set image.tag=ci
  --set license.instanceSecret=true --wait=false)

# A reinstall under the same release name adopts the kept Secrets and keeps
# the key.
helm install "$release" deploy/chart "${install_args[@]}" >/dev/null
test "$(state_key)" = "$key_before" || {
  echo "FAIL: reinstall under the same name replaced the state key"; exit 1;
}
helm uninstall "$release" --namespace "$namespace" >/dev/null

# Another release name in the same namespace is refused: the kept Secrets
# still belong to the old release.
other_release="kwatch-lifecycle-renamed"
if out=$(helm install "$other_release" deploy/chart "${install_args[@]}" 2>&1)
then
  echo "FAIL: a different release name adopted the kept key Secrets"
  helm uninstall "$other_release" --namespace "$namespace" >/dev/null || true
  exit 1
fi
grep -q "kwatch-.*-key" <<<"$out" || {
  echo "FAIL: renamed install failed for another reason: $out"; exit 1;
}

# --take-ownership lets the new name adopt them, and the key stays.
helm install "$other_release" deploy/chart "${install_args[@]}" \
  --take-ownership >/dev/null
test "$(state_key)" = "$key_before" || {
  echo "FAIL: --take-ownership replaced the state key"; exit 1;
}
helm uninstall "$other_release" --namespace "$namespace" >/dev/null

echo "Helm CRD lifecycle test passed."
