#!/usr/bin/env bash
# Runs one Aurora Lab scenario against kwatch and saves what kwatch sent.
#
#   run.sh <scenario prefix> <output dir>
#
# LAB_DIR     checkout of Arvo-AI/aurora-lab
# KWATCH_DIR  checkout of the kwatch version under test
# KWATCH_SHA  its commit; images kwatch:e2e-$KWATCH_SHA and
#             kwatch-e2e-receiver:$KWATCH_SHA are loaded in Docker
set -euo pipefail

scenario=$1
mkdir -p "$2"
out=$(cd "$2" && pwd)
: "${LAB_DIR:?}" "${KWATCH_DIR:?}" "${KWATCH_SHA:?}"
: "${NODE_AGE:=720}" "${WATCH:=1200}"
here=$(cd "$(dirname "$0")" && pwd)
lab=$(cd "$LAB_DIR" && pwd)
dir=$(find "$lab/scenarios" -maxdepth 1 -type d -name "$scenario-*")
[ -d "$dir" ] || { echo "unknown scenario: $scenario" >&2; exit 2; }
cluster=aurora-lab
export KUBECONFIG="$lab/.kubeconfig"
stamp() { date -u +%Y-%m-%dT%H:%M:%SZ; }

created=$(date +%s)
"$lab/lab.sh" up
"$lab/lab.sh" reset

# kwatch, as the e2e suite installs it.
image="kwatch:e2e-$KWATCH_SHA"
receiver="kwatch-e2e-receiver:$KWATCH_SHA"
kind load docker-image "$image" "$receiver" --name "$cluster"
sed "s#kwatch-e2e-receiver:e2e#$receiver#" \
	"$KWATCH_DIR/test/e2e/receiver/deployment.yaml" | kubectl apply -f -
kubectl apply -f "$KWATCH_DIR/deploy/crd.yaml"
kubectl wait --for=condition=Established \
	crd/kwatchconfigs.kwatch.abahmed.dev --timeout=120s
kubectl create namespace kwatch
url=http://kwatch-e2e-receiver.kwatch-e2e-system.svc.cluster.local:8080
kubectl -n kwatch create secret generic kwatch \
	--from-file=config.yaml="$here/kwatch-config.yaml" \
	--from-literal=webhook-url="$url/webhook"
sed -e "s#image: ghcr.io/abahmed/kwatch:.*#image: $image#" \
	-e 's#imagePullPolicy: IfNotPresent#imagePullPolicy: Never#' \
	"$KWATCH_DIR/deploy/deploy.yaml" | kubectl apply -f -
kubectl -n kwatch set env deployment/kwatch \
	KWATCH_EDITION_OVERRIDE=pro KWATCH_TELEMETRY=false
kubectl -n kwatch-e2e-system rollout status \
	deployment/kwatch-e2e-receiver --timeout=5m
kubectl -n kwatch rollout status deployment/kwatch --timeout=10m

wait_for=$((created + NODE_AGE - $(date +%s)))
[ "$wait_for" -le 0 ] || sleep "$wait_for"

messages() {
	kubectl get --raw "/api/v1/namespaces/kwatch-e2e-system/services/\
kwatch-e2e-receiver:8080/proxy/requests"
}
messages >"$out/before.json"

injected=$(stamp)
(cd "$dir" && bash -euo pipefail -c "source break.sh")
visible=""
for _ in $(seq 1 120); do
	if (cd "$dir" && bash -c "source check.sh"); then
		visible=$(stamp)
		break
	fi
	sleep 5
done
[ -n "$visible" ] || echo "the fault never became visible" >&2
sleep "$WATCH"

messages >"$out/after.json"
cat >"$out/run.json" <<EOF
{"scenario": "$(basename "$dir")", "kwatch": "$KWATCH_SHA",
 "injected": "$injected", "visible": "$visible", "ended": "$(stamp)"}
EOF
kubectl -n kwatch logs deployment/kwatch >"$out/kwatch.log" 2>&1 || true
"$lab/lab.sh" evidence "$scenario" "$out/evidence" || true
[ -n "$visible" ]
