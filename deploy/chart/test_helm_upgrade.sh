#!/usr/bin/env bash
set -euo pipefail

# Requires a disposable kind cluster with the current image loaded as
# kwatch:ci. Upgrades a real v0.10.5 install to the current build: Helm
# with the 0.10.5 values file, and the raw manifest, whose Deployment
# selector changed and so needs the Deployment deleted first.
old_tag="v0.10.5"
release="kwatch"
namespace="kwatch-upgrade"
manifest_ns="kwatch"
root_dir="$(cd "$(dirname "$0")/../.." && pwd)"
old_values="$root_dir/deploy/chart/testdata/values-0.10.5.yaml"
old_config="$root_dir/deploy/chart/testdata/values-0.10.5-config.yaml"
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
  kubectl -n "$1" describe deployment || true
  kubectl -n "$1" logs deployment/kwatch --tail=100 || true
}

git -C "$root_dir" fetch --quiet --depth 1 origin \
  "refs/tags/$old_tag:refs/tags/$old_tag"
git -C "$root_dir" archive "$old_tag" deploy | tar -x -C "$work"

echo "=== Helm: $old_tag -> current ==="
# 0.10.x releases were installed with Helm 3 (client-side apply); the
# upgrade keeps the release's method ("auto").
helm install "$release" "$work/deploy/chart" --namespace "$namespace" \
  --server-side=false \
  --create-namespace -f "$old_values" -f "$old_config" --set image.tag="$old_tag" --wait \
  --timeout 3m || { dump "$namespace"; exit 1; }
new_values=(-f "$old_values" -f "$old_config" --set image.repository=kwatch
  --set image.tag=ci --set image.pullPolicy=Never
  --set config.telemetry.enabled=false)
image_of() {
  kubectl -n "$1" get deployment kwatch \
    -o jsonpath='{.spec.template.spec.containers[0].image}'
}
# A key the license check refuses stops the upgrade before anything
# changes: the old version keeps running.
if helm upgrade "$release" "$root_dir/deploy/chart" \
  --namespace "$namespace" "${new_values[@]}" \
  --set license.key=not-a-key --timeout 5m; then
  echo "FAIL: a bad license key did not stop the upgrade"; exit 1
fi
kubectl -n "$namespace" logs "job/$release-license-check" |
  grep -Fxq "result=bad_key" || {
  echo "FAIL: the license check did not say bad_key"
  kubectl -n "$namespace" describe "job/$release-license-check" || true
  exit 1
}
case $(image_of "$namespace") in
  *":$old_tag") echo "PASS: a refused key leaves the old version running" ;;
  *) echo "FAIL: the refused upgrade changed the Deployment"; exit 1 ;;
esac
# kwatch:ci has no license here, so it comes up and says that it does not
# watch; the e2e jobs run the licensed one.
wait_unlicensed() {
  for _ in $(seq 1 60); do
    if kubectl -n "$1" logs deployment/kwatch --tail=200 2>/dev/null |
      grep -q "not ready: no license key"; then
      return 0
    fi
    sleep 3
  done
  dump "$1"
  echo "FAIL: the upgraded kwatch does not say that it has no license key"
  exit 1
}
helm upgrade "$release" "$root_dir/deploy/chart" --namespace "$namespace" \
  "${new_values[@]}" --set license.instanceSecret=true --wait=false ||
  { dump "$namespace"; exit 1; }
wait_unlicensed "$namespace"
image=$(image_of "$namespace")
test "$image" = "kwatch:ci" || {
  echo "FAIL: upgraded Deployment runs $image"; exit 1;
}
echo "PASS: Helm upgrade"
# Cluster-scoped names (ClusterRole kwatch) are shared with the manifest.
helm uninstall "$release" --namespace "$namespace" --wait >/dev/null

echo "=== Manifest: $old_tag -> current ==="
kubectl apply -f "$work/deploy/deploy.yaml" >/dev/null
if out=$(kubectl apply -f "$root_dir/deploy/deploy.yaml" 2>&1); then
  echo "FAIL: apply over $old_tag was expected to hit the selector change"
  exit 1
fi
grep -Fq "field is immutable" <<<"$out" || {
  echo "FAIL: unexpected apply error: $out"; exit 1;
}
# The documented upgrade steps: the configuration moves from the
# ConfigMap to the Secret kwatch, then delete the Deployment and apply.
kubectl -n "$manifest_ns" create secret generic kwatch \
  --from-literal=config.yaml='{app: {clusterName: upgrade-test}, telemetry: {enabled: false}}'
kubectl -n "$manifest_ns" delete deployment kwatch --wait
kubectl apply -f "$root_dir/deploy/deploy.yaml" >/dev/null
container='/spec/template/spec/containers/0'
kubectl -n "$manifest_ns" patch deployment kwatch --type=json -p "[
  {\"op\":\"replace\",\"path\":\"$container/image\",\"value\":\"kwatch:ci\"},
  {\"op\":\"replace\",\"path\":\"$container/imagePullPolicy\",
   \"value\":\"Never\"}]"
wait_unlicensed "$manifest_ns"
echo "PASS: manifest upgrade"

echo "Upgrade from $old_tag passed."
