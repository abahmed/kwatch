#!/usr/bin/env bash
set -euo pipefail

# Requires a disposable kind cluster with the current image loaded as
# kwatch:ci. Upgrades a real v2.0.0 install, alone and with one standby,
# to the current build's StatefulSet: Helm (twice, as the second upgrade
# retires the v2.0 Deployment once the StatefulSet is ready) and the raw
# manifest with the legacy Deployment patch.
old_tag="v2.0.0"
release="kwatch"
namespace="kwatch-upgrade"
manifest_ns="kwatch"
root_dir="$(cd "$(dirname "$0")/../.." && pwd)"
work="$(mktemp -d)"

# shellcheck source=scripts/require-kind-context.sh
. "$root_dir/scripts/require-kind-context.sh"
require_kind_context "" || exit 2

cleanup() {
  helm uninstall "$release" --namespace "$namespace" >/dev/null 2>&1 || true
  kubectl delete namespace "$namespace" "$manifest_ns" \
    --ignore-not-found >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT

dump() {
  kubectl get pods -A -o wide || true
  kubectl -n "$1" describe deployment,statefulset || true
  kubectl -n "$1" logs statefulset/kwatch --tail=100 || true
}

git -C "$root_dir" fetch --quiet --depth 1 origin \
  "refs/tags/$old_tag:refs/tags/$old_tag"
git -C "$root_dir" archive "$old_tag" deploy | tar -x -C "$work"

image_of() {
  kubectl -n "$1" get "$2" kwatch \
    -o jsonpath='{.spec.template.spec.containers[0].image}'
}
replicas_of() {
  kubectl -n "$1" get statefulset kwatch -o jsonpath='{.spec.replicas}'
}
# kwatch:ci has no license here, so it comes up and says that it does not
# watch; the e2e jobs run the licensed one.
wait_unlicensed() {
  for _ in $(seq 1 60); do
    if kubectl -n "$1" logs "$2" --tail=200 2>/dev/null |
      grep -q "not ready: no license key"; then
      return 0
    fi
    sleep 3
  done
  dump "$1"
  echo "FAIL: $2 does not say that it has no license key"
  exit 1
}

new_values=(--set image.repository=kwatch --set image.tag=ci
  --set image.pullPolicy=Never --set license.instanceSecret=true)

helm_upgrade_from() {
  local standbys=$1
  echo "=== Helm: $old_tag with $standbys standby -> current ==="
  helm install "$release" "$work/deploy/chart" --namespace "$namespace" \
    --create-namespace --set image.tag="$old_tag" \
    --set license.instanceSecret=true --set standby.replicas="$standbys" \
    --wait=false || { dump "$namespace"; exit 1; }
  wait_unlicensed "$namespace" deployment/kwatch
  # The first upgrade finds the v2.0 Deployment on its claim and keeps it
  # as the migration seat while the StatefulSet copies its state. The v2
  # value standby.replicas still counts.
  helm upgrade "$release" "$root_dir/deploy/chart" --namespace "$namespace" \
    "${new_values[@]}" --set standby.replicas="$standbys" \
    --wait=false || { dump "$namespace"; exit 1; }
  test "$(replicas_of "$namespace")" = "$((standbys + 1))" || {
    echo "FAIL: standby.replicas=$standbys did not become $((standbys + 1)) pods"
    exit 1
  }
  test "$(image_of "$namespace" deployment)" = "kwatch:ci" || {
    echo "FAIL: the migration seat does not run the current build"; exit 1
  }
  wait_unlicensed "$namespace" statefulset/kwatch
  # The second upgrade renders the same StatefulSet: the claim template
  # guard passes and the count stays.
  helm upgrade "$release" "$root_dir/deploy/chart" --namespace "$namespace" \
    "${new_values[@]}" --set standby.replicas="$standbys" \
    --wait=false || { dump "$namespace"; exit 1; }
  test "$(replicas_of "$namespace")" = "$((standbys + 1))" || {
    echo "FAIL: a second upgrade changed the replica count"; exit 1
  }
  # The v2.0 claim is kept whatever happens to the Deployment.
  kubectl -n "$namespace" get pvc kwatch-data >/dev/null || {
    echo "FAIL: the upgrade deleted the v2.0 claim"; exit 1
  }
  echo "PASS: Helm upgrade with $standbys standby"
  # Cluster-scoped names (ClusterRole kwatch) are shared with the manifest.
  helm uninstall "$release" --namespace "$namespace" --wait >/dev/null
  kubectl delete namespace "$namespace" --wait >/dev/null
}

helm_upgrade_from 0
helm_upgrade_from 1

echo "=== Helm: a refused license key stops the upgrade ==="
helm install "$release" "$work/deploy/chart" --namespace "$namespace" \
  --create-namespace --set image.tag="$old_tag" \
  --set license.instanceSecret=true --wait=false
if helm upgrade "$release" "$root_dir/deploy/chart" \
  --namespace "$namespace" --set image.repository=kwatch \
  --set image.tag=ci --set image.pullPolicy=Never \
  --set license.key=not-a-key --timeout 5m; then
  echo "FAIL: a bad license key did not stop the upgrade"; exit 1
fi
kubectl -n "$namespace" logs "job/$release-license-check" |
  grep -Fxq "result=bad_key" || {
  echo "FAIL: the license check did not say bad_key"
  kubectl -n "$namespace" describe "job/$release-license-check" || true
  exit 1
}
case $(image_of "$namespace" deployment) in
  *":$old_tag") echo "PASS: a refused key leaves the old version running" ;;
  *) echo "FAIL: the refused upgrade changed the Deployment"; exit 1 ;;
esac
if kubectl -n "$namespace" get statefulset kwatch >/dev/null 2>&1; then
  echo "FAIL: the refused upgrade created the StatefulSet"; exit 1
fi
helm uninstall "$release" --namespace "$namespace" --wait >/dev/null

echo "=== Manifest: $old_tag -> current ==="
kubectl apply -f "$work/deploy/deploy.yaml" >/dev/null
kubectl -n "$manifest_ns" create secret generic kwatch \
  --from-literal=config.yaml='{app: {clusterName: upgrade-test}, telemetry: {enabled: false}}'
# The documented steps: apply the manifest, which also brings the Secrets
# and grants replica mode needs, put the v2.0 Deployment into replica mode,
# then retire it once a pod is ready.
use_ci_image() {
  kubectl -n "$manifest_ns" set image "$1" kwatch=kwatch:ci
  kubectl -n "$manifest_ns" patch "$1" --type=json -p '[
    {"op":"replace",
     "path":"/spec/template/spec/containers/0/imagePullPolicy",
     "value":"Never"}]'
}
kubectl apply -f "$root_dir/deploy/deploy.yaml" >/dev/null
use_ci_image statefulset/kwatch
# A pod still waiting for the release image keeps a StatefulSet from
# moving on to the next revision.
kubectl -n "$manifest_ns" delete pod kwatch-0 --ignore-not-found
kubectl -n "$manifest_ns" patch deployment kwatch \
  --patch-file "$root_dir/deploy/legacy-deployment-patch.yaml" >/dev/null
use_ci_image deployment/kwatch
wait_unlicensed "$manifest_ns" deployment/kwatch
wait_unlicensed "$manifest_ns" statefulset/kwatch
kubectl -n "$manifest_ns" delete deployment kwatch --wait
# The manifest sets no count: a scale survives the next apply.
kubectl -n "$manifest_ns" scale statefulset kwatch --replicas=2
kubectl apply -f "$root_dir/deploy/deploy.yaml" >/dev/null
test "$(replicas_of "$manifest_ns")" = 2 || {
  echo "FAIL: kubectl apply reset the replica count"; exit 1
}
echo "PASS: manifest upgrade"

echo "Upgrade from $old_tag passed."
