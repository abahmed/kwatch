#!/bin/sh

set -eu
# pipefail is not POSIX; enable it where the shell supports it.
# shellcheck disable=SC3040
(set -o pipefail) 2>/dev/null && set -o pipefail

default_root=$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)
harness_root=${KWATCH_HARNESS_ROOT:-${KWATCH_REPO_ROOT:-$default_root}}
candidate_root=${KWATCH_CANDIDATE_ROOT:-$harness_root}
cd "$harness_root"

: "${KIND_CLUSTER_NAME:=kwatch-e2e}"
: "${ARTIFACTS:=$(mktemp -d)}"
: "${KWATCH_IMAGE:=kwatch:e2e}"
: "${KWATCH_E2E:=true}"
: "${KEEP_CLUSTER:=false}"
: "${SUITE_TIMEOUT:=60m}"
: "${SOURCE_REF:=main}"
: "${BUILD_DATE:=$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
: "${KWATCH_CONFIG_FILE:=test/e2e/testdata/base-config.yaml}"
: "${METRICS_SERVER_VERSION:=v0.7.2}"
default_metrics_checksum=f103539a54ed72efe66616afc74a8bfaed651703cb391879\
7599046af5617441
: "${METRICS_SERVER_MANIFEST_SHA256:=$default_metrics_checksum}"

install_only=false
case "${1:-}" in
--install-only)
	install_only=true
	;;
"")
	;;
*)
	echo "usage: $0 [--install-only]" >&2
	exit 2
	;;
esac

status=0
built_images=""
sanitize_bin=""
metrics_manifest=""
kubeconfig_file=""
kwatch_manifest=""
# The workload that runs Kwatch: a StatefulSet since v2.1, a Deployment in
# an older candidate (compare mode). Set from the candidate manifest below.
kwatch_workload=statefulset
previous_root=""
previous_worktree=""
previous_dir=""
previous_pid=""
previous_image=""
cluster_created=false
kind_pid=""
warm_pid=""
metrics_pid=""
images_pid=""
sampler_pid=""

require_tool() {
	if ! command -v "$1" >/dev/null 2>&1; then
		echo "required tool is missing: $1" >&2
		exit 2
	fi
}

# json_escape prints $1 as a JSON string body: backslash, quote and control
# characters are escaped. jq is used when present.
json_escape() {
	if command -v jq >/dev/null 2>&1; then
		printf '%s' "$1" | jq -Rrs '@json | .[1:-1]'
		return
	fi
	printf '%s' "$1" | awk '
		BEGIN { ORS = "" }
		{
			if (NR > 1) printf "\\n"
			gsub(/\\/, "\\\\")
			gsub(/"/, "\\\"")
			gsub(/\t/, "\\t")
			gsub(/\r/, "\\r")
			print
		}'
}

# family_regex prints an anchored -run pattern of every covered test whose
# coverage.yaml entry has the given family, or nothing for an unknown one.
family_regex() {
	awk -v want="$1" '
		function flush() {
			if (family == want && status == "covered" && test != "" &&
				!(test in seen)) {
				seen[test] = 1
				names = names (names == "" ? "" : "|") test
			}
			family = ""; status = ""; test = ""
		}
		/^  - id:/ { flush() }
		/^    family:/ { family = $2 }
		/^    status:/ { status = $2 }
		/^    test:/ { test = $2 }
		END {
			flush()
			if (names != "") print "^(" names ")$"
		}
	' "$harness_root/test/e2e/coverage/coverage.yaml"
}

collect_diagnostics() {
	mkdir -p "$ARTIFACTS"
	requested_ref_json=$(json_escape "$SOURCE_REF")
	resolved_sha_json=$(json_escape "${source_sha:-unknown}")
	cluster_name_json=$(json_escape "$KIND_CLUSTER_NAME")
	kwatch_image_json=$(json_escape "$KWATCH_IMAGE")
	reported_version_json=$(json_escape "${REPORTED_VERSION:-}")
	config_hash=$(sha256sum "$KWATCH_CONFIG_FILE" 2>/dev/null |
		awk '{print $1}' || true)
	cat >"$ARTIFACTS/metadata.json" <<EOF
{
  "requestedRef": "$requested_ref_json",
  "resolvedSHA": "$resolved_sha_json",
  "clusterName": "$cluster_name_json",
  "kwatchImage": "$kwatch_image_json",
  "reportedVersion": "$reported_version_json",
  "configurationHash": "$config_hash",
  "startedAt": "${started_at:-unknown}"
}
EOF
	cat >"$ARTIFACTS/metadata.env" <<EOF
requested_ref=$SOURCE_REF
resolved_sha=${source_sha:-unknown}
cluster_name=$KIND_CLUSTER_NAME
kwatch_image=$KWATCH_IMAGE
kwatch_config_file=$KWATCH_CONFIG_FILE
reported_version=${REPORTED_VERSION:-}
configuration_hash=$config_hash
scenario_regex=${SCENARIO_REGEX:-TestScenario}
scenario_family=${SCENARIO_FAMILY:-}
scenario_shard=${SCENARIO_SHARD:-}
started_at=${started_at:-unknown}
EOF
	cat >"$ARTIFACTS/results.json" <<EOF
{
  "exitCode": ${status:-2},
  "passed": $([ "${status:-2}" -eq 0 ] && printf true || printf false),
  "finishedAt": "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
}
EOF
	if [ "$cluster_created" != true ]; then
		return
	fi
	kubectl get pods -A -o yaml 2>&1 | sanitize_to "$ARTIFACTS/pods.yaml" || true
	kubectl get events -A --sort-by=.lastTimestamp -o yaml \
		2>&1 | sanitize_to "$ARTIFACTS/events.yaml" || true
	kubectl get nodes -o yaml 2>&1 | sanitize_to "$ARTIFACTS/nodes.yaml" || true
	kubectl get leases -A -o yaml 2>&1 | \
		sanitize_to "$ARTIFACTS/leases.yaml" || true
	kubectl -n kwatch get sts,deploy,pvc,serviceaccount,role,rolebinding \
		-o yaml 2>&1 | sanitize_to "$ARTIFACTS/kwatch-resources.yaml" || true
	kubectl -n kwatch get "$kwatch_workload" kwatch -o yaml 2>&1 | \
		sanitize_to "$ARTIFACTS/kwatch-$kwatch_workload.yaml" || true
	kubectl -n kwatch get configmaps -o yaml 2>&1 | \
		sanitize_to "$ARTIFACTS/kwatch-configmaps.yaml" || true
	for pod in $(kubectl -n kwatch get pods -l app=kwatch \
		-o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' \
		2>/dev/null || true); do
		kubectl -n kwatch logs "$pod" 2>&1 | \
			sanitize_to "$ARTIFACTS/kwatch-${pod}.log" || true
		kubectl -n kwatch logs "$pod" --previous 2>&1 | \
			sanitize_to "$ARTIFACTS/kwatch-${pod}-previous.log" || true
	done
	for resource in statefulset deployment persistentvolumeclaim \
		serviceaccount role rolebinding; do
		kubectl -n kwatch describe "$resource" 2>&1 | \
			sanitize_to "$ARTIFACTS/kwatch-${resource}.describe" || true
	done
	capture_http_diagnostics
	if [ "${status:-2}" -ne 0 ]; then
		diag_scrape
		diag_dump
	fi
	kind export logs "$ARTIFACTS/kind-logs" \
		--name "$KIND_CLUSTER_NAME" >/dev/null 2>&1 || true
	if ! "$harness_root/scripts/check-e2e-artifacts.sh" "$ARTIFACTS"; then
		quarantine_unsafe_artifacts
	fi
}

# quarantine_unsafe_artifacts redacts the unsafe lines of every file that
# fails the safety check, so the rest of a failing run's diagnostics survive.
# A file that cannot be redacted (binary content) is removed.
quarantine_unsafe_artifacts() {
	quarantine_log="$ARTIFACTS/artifact-safety-quarantine.txt"
	printf '%s\n' \
		'artifact safety check found one or more unsafe files' \
		>"$quarantine_log"
	while IFS= read -r artifact; do
		if "$harness_root/scripts/check-e2e-artifacts.sh" "$artifact"; then
			continue
		fi
		if "$harness_root/scripts/check-e2e-artifacts.sh" --redact \
			"$artifact"; then
			printf 'redacted=%s\n' "${artifact#"$ARTIFACTS"/}" \
				>>"$quarantine_log"
		else
			printf 'removed=%s\n' "${artifact#"$ARTIFACTS"/}" \
				>>"$quarantine_log"
			rm -f "$artifact"
		fi
	done <<EOF
$(find "$ARTIFACTS" -type f ! -name 'artifact-safety-quarantine.txt')
EOF
}

capture_http_diagnostics() {
	mkdir -p "$ARTIFACTS/kwatch" "$ARTIFACTS/receiver"
	receiver_pod=$(kubectl -n kwatch-e2e-system get pods \
		-l app=kwatch-e2e-receiver -o jsonpath='{.items[0].metadata.name}' \
		2>/dev/null || true)
	if [ -n "$receiver_pod" ]; then
		kubectl -n kwatch-e2e-system port-forward "pod/$receiver_pod" \
		18080:8080 >"$ARTIFACTS/receiver/port-forward.log" 2>&1 &
		receiver_forward=$!
		wait_for_http http://127.0.0.1:18080/healthz || true
		curl -fsS http://127.0.0.1:18080/requests 2>&1 | \
			sanitize_to "$ARTIFACTS/receiver/requests.json" || true
		curl -fsS http://127.0.0.1:18080/control 2>&1 | \
			sanitize_to "$ARTIFACTS/receiver/control.json" || true
		kill "$receiver_forward" >/dev/null 2>&1 || true
	fi
	find_kwatch_leader
	if [ -z "$leader_pod" ]; then
		return
	fi
	printf '%s\n' "$leader_pod" >"$ARTIFACTS/kwatch/leader.txt"
	kubectl -n kwatch port-forward "pod/$leader_pod" 18081:8060 \
		>"$ARTIFACTS/kwatch/port-forward.log" 2>&1 &
	kwatch_forward=$!
	wait_for_http http://127.0.0.1:18081/healthz || true
	for endpoint in healthz readyz availabilityz health metrics; do
		curl -fsS "http://127.0.0.1:18081/$endpoint" 2>&1 | \
			sanitize_to "$ARTIFACTS/kwatch/$endpoint" || true
	done
	kill "$kwatch_forward" >/dev/null 2>&1 || true
}

find_kwatch_leader() {
	leader_pod=""
	port=18082
	for pod in $(kubectl -n kwatch get pods -l app=kwatch \
		-o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' \
		2>/dev/null || true); do
		kubectl -n kwatch port-forward "pod/$pod" "$port:8060" \
			>/dev/null 2>&1 &
		forward=$!
		if wait_for_http "http://127.0.0.1:$port/readyz" &&
			curl -fsS "http://127.0.0.1:$port/readyz" \
			>/dev/null 2>&1; then
			leader_pod=$pod
			kill "$forward" >/dev/null 2>&1 || true
			return
		fi
		kill "$forward" >/dev/null 2>&1 || true
		port=$((port + 1))
	done
}

sanitize_to() {
	if [ -z "$sanitize_bin" ]; then
		return 1
	fi
	"$sanitize_bin" >"$1"
}

wait_for_http() {
	url=$1
	attempt=0
	while [ "$attempt" -lt 20 ]; do
		if curl -fsS "$url" >/dev/null 2>&1; then
			return 0
		fi
		attempt=$((attempt + 1))
		sleep 1
	done
	return 1
}

cleanup() {
	status=${1:-$?}
	trap - EXIT INT TERM
	if [ -n "$kind_pid" ]; then
		wait "$kind_pid" >/dev/null 2>&1 || true
	fi
	for background in $warm_pid $metrics_pid $images_pid $sampler_pid \
		$previous_pid; do
		kill "$background" >/dev/null 2>&1 || true
	done
	collect_diagnostics
	if [ "$KEEP_CLUSTER" != true ] && [ "$cluster_created" = true ]; then
		kind delete cluster --name "$KIND_CLUSTER_NAME" >/dev/null 2>&1 || true
	fi
	for image in $built_images; do
		docker image rm "$image" >/dev/null 2>&1 || true
	done
	if [ -n "$sanitize_bin" ]; then
		rm -f "$sanitize_bin"
	fi
	if [ -n "$metrics_manifest" ]; then
		rm -f "$metrics_manifest"
	fi
	if [ -n "$kubeconfig_file" ]; then
		rm -f "$kubeconfig_file"
	fi
	if [ -n "$kwatch_manifest" ]; then
		rm -f "$kwatch_manifest"
	fi
	if [ -n "$previous_dir" ]; then
		rm -rf "$previous_dir"
	fi
	if [ -n "$previous_worktree" ]; then
		git worktree remove --force "$previous_worktree" >/dev/null 2>&1 ||
			true
	fi
	exit "$status"
}

# previous_checkout sets previous_root to the v2.0 release the migration
# scenarios start from: KWATCH_V2_ROOT, a checkout of it, or KWATCH_V2_REF,
# its tag, checked out here in a worktree that cleanup removes. Without
# either previous_root stays empty and those scenarios skip.
previous_checkout() {
	if [ -n "${KWATCH_V2_ROOT:-}" ]; then
		previous_root=$KWATCH_V2_ROOT
		return
	fi
	if [ -z "${KWATCH_V2_REF:-}" ]; then
		return
	fi
	# Only a release tag, so the value can never become a git option.
	if ! printf '%s\n' "$KWATCH_V2_REF" |
		grep -Eqx 'v[0-9]+\.[0-9]+\.[0-9]+'; then
		echo "KWATCH_V2_REF is not a release tag: $KWATCH_V2_REF" >&2
		exit 2
	fi
	previous_sha=$(git rev-parse --verify --quiet \
		"refs/tags/$KWATCH_V2_REF^{commit}" 2>/dev/null || true)
	if [ -z "$previous_sha" ]; then
		git fetch --depth=1 -- origin "refs/tags/$KWATCH_V2_REF"
		previous_sha=$(git rev-parse 'FETCH_HEAD^{commit}')
	fi
	previous_worktree=$(mktemp -d "${TMPDIR:-/tmp}/kwatch-v2.XXXXXX")
	rmdir "$previous_worktree"
	git worktree add --detach "$previous_worktree" "$previous_sha" \
		>/dev/null
	previous_root=$previous_worktree
}

# previous_image_start checks the v2.0 checkout and starts building its
# licensetest image in the background, unless KWATCH_V2_IMAGE names one
# that is already in Docker.
previous_image_start() {
	for required_file in Dockerfile deploy/deploy.yaml deploy/standby.yaml \
		deploy/standby-patch.yaml; do
		if [ ! -f "$previous_root/$required_file" ]; then
			echo "the v2.0 checkout is missing $required_file" >&2
			exit 2
		fi
	done
	previous_image=${KWATCH_V2_IMAGE:-kwatch:e2e-v2-${source_sha}}
	if docker image inspect "$previous_image" >/dev/null 2>&1; then
		return
	fi
	docker build --load --tag "$previous_image" \
		--build-arg GO_BUILD_TAGS=licensetest \
		--build-arg RELEASE_VERSION=e2e \
		--build-arg GIT_COMMIT="${previous_sha:-unknown}" \
		--build-arg BUILD_DATE="$BUILD_DATE" "$previous_root" &
	previous_pid=$!
	built_images="$built_images $previous_image"
}

# previous_manifests_write loads the v2.0 image into Kind and writes the
# v2.0 manifests with that image to previous_dir, outside $ARTIFACTS
# because deploy.yaml holds data-less Secrets.
previous_manifests_write() {
	if [ -n "$previous_pid" ]; then
		wait "$previous_pid"
		previous_pid=""
	fi
	kind load docker-image "$previous_image" --name "$KIND_CLUSTER_NAME"
	previous_dir=$(mktemp -d)
	previous_expr="s#^\([[:space:]]*image:\) ghcr.io/abahmed/kwatch:.*#\1"
	previous_expr="$previous_expr $previous_image#"
	for file in deploy.yaml standby.yaml standby-patch.yaml; do
		sed -e "$previous_expr" -e "$pull_expr" \
			"$previous_root/deploy/$file" >"$previous_dir/$file"
	done
	for file in deploy.yaml standby.yaml; do
		if ! grep -q "image: $previous_image\$" "$previous_dir/$file"; then
			echo "failed to substitute the v2.0 image into $file" >&2
			exit 1
		fi
	done
}

# Validate the selection before any image or cluster work.
if [ -n "${SCENARIO_FAMILY:-}" ]; then
	if [ -n "${SCENARIO_REGEX:-}" ] || [ -n "${SCENARIOS:-}" ]; then
		echo "SCENARIO_FAMILY cannot be combined with SCENARIO_REGEX" \
			"or SCENARIOS" >&2
		exit 2
	fi
	if [ -z "$(family_regex "$SCENARIO_FAMILY")" ]; then
		echo "unknown SCENARIO_FAMILY: $SCENARIO_FAMILY" >&2
		exit 2
	fi
fi

# shellcheck source=scripts/kind-diagnostics.sh
. "$harness_root/scripts/kind-diagnostics.sh"

require_tool docker
require_tool kind
require_tool kubectl
require_tool go
require_tool curl

# Every kubectl call below, including the diagnostics collected on failure,
# uses this script's own kubeconfig, never the developer's default one. The
# file is empty until kind writes the new cluster into it, so an early
# failure cannot reach any other cluster.
kubeconfig_file=$(mktemp)
export KUBECONFIG="$kubeconfig_file"
trap cleanup EXIT INT TERM

# The cluster needs nothing but its own config, so it is the first thing
# started and everything else below overlaps with its creation (about 40
# seconds). cluster_created is set first so a failed run still deletes the
# cluster in cleanup.
cluster_created=true
kind create cluster \
	--name "$KIND_CLUSTER_NAME" \
	--kubeconfig "$kubeconfig_file" \
	--config test/e2e/testdata/kind-config.yaml &
kind_pid=$!

# KWATCH_IMAGES_ARCHIVE is the gzip tar saved by scripts/build-e2e-images.sh.
# Loading it into Docker also overlaps with the cluster creation.
if [ -n "${KWATCH_IMAGES_ARCHIVE:-}" ]; then
	docker load --input "$KWATCH_IMAGES_ARCHIVE" >/dev/null &
	images_pid=$!
fi

# Compile the test binary now, so the build cache is warm when the tests
# start. A failure here is harmless: the real run reports it.
if [ "$install_only" != true ]; then
	go test -tags=e2e -count=1 -run '^$' ./test/e2e/... \
		>/dev/null 2>&1 &
	warm_pid=$!
fi

# The metrics-server manifest is kept in the repository, so a GitHub
# release-download outage cannot fail the run; the checksum still pins it.
metrics_manifest=$(mktemp)
cp "test/e2e/testdata/metrics-server-$METRICS_SERVER_VERSION.yaml" \
	"$metrics_manifest" &
metrics_pid=$!

sanitize_bin=$(mktemp)
go build -o "$sanitize_bin" ./cmd/kwatch-e2e-sanitize

started_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)
source_sha=${KWATCH_SOURCE_SHA:-$(git rev-parse HEAD)}
mkdir -p "$ARTIFACTS"
for required_file in Dockerfile deploy/crd.yaml deploy/deploy.yaml; do
	if [ ! -f "$candidate_root/$required_file" ]; then
		echo "candidate is missing $required_file" >&2
		exit 2
	fi
done
if ! grep -q '^kind: StatefulSet$' "$candidate_root/deploy/deploy.yaml"; then
	kwatch_workload=deployment
fi
receiver_image="kwatch-e2e-receiver:${source_sha}"
workload_image="kwatch-e2e-workload:${source_sha}"
receiver_host="kwatch-e2e-receiver.kwatch-e2e-system.svc.cluster.local"
receiver_url="http://${receiver_host}:8080/webhook"
default_kwatch_image=false
if [ "$KWATCH_IMAGE" = kwatch:e2e ]; then
	KWATCH_IMAGE="kwatch:e2e-${source_sha}"
	default_kwatch_image=true
fi

if [ "$install_only" != true ]; then
	previous_checkout
fi
if [ -n "$previous_root" ]; then
	previous_image_start
fi

# KWATCH_PREBUILT_IMAGES=true means an earlier CI job built the images and
# loaded them into Docker; they are only checked here, never removed.
if [ "${KWATCH_PREBUILT_IMAGES:-false}" = true ]; then
	if [ -n "$images_pid" ]; then
		wait "$images_pid"
		images_pid=""
	fi
	for image in "$KWATCH_IMAGE" "$receiver_image" "$workload_image"; do
		if ! docker image inspect "$image" >/dev/null 2>&1; then
			echo "prebuilt image is missing: $image" >&2
			exit 1
		fi
	done
else
	BUILD_KWATCH_IMAGE="$default_kwatch_image" \
		KWATCH_SOURCE_SHA="$source_sha" BUILD_DATE="$BUILD_DATE" \
		KWATCH_CANDIDATE_ROOT="$candidate_root" \
		"$harness_root/scripts/build-e2e-images.sh"
	built_images="$built_images $receiver_image $workload_image"
	if [ "$default_kwatch_image" = true ]; then
		built_images="$KWATCH_IMAGE $built_images"
	fi
fi

wait "$kind_pid"
kind_pid=""
# shellcheck source=scripts/require-kind-context.sh
. "$harness_root/scripts/require-kind-context.sh"
require_kind_context "kind-$KIND_CLUSTER_NAME"
# Kwatch starts as early as possible, because its startup window (and the
# wait the scenarios make for it to end) runs from the moment it starts.
# Only what it needs at once is done first: its image, the receiver it
# reports to, and its own manifests. The workload image and the
# metrics-server rollout are finished while Kwatch starts.
kind load docker-image "$KWATCH_IMAGE" --name "$KIND_CLUSTER_NAME"
kind load docker-image "$receiver_image" --name "$KIND_CLUSTER_NAME"
kind load docker-image "$workload_image" --name "$KIND_CLUSTER_NAME" &
workload_load_pid=$!

wait "$metrics_pid"
metrics_pid=""
metrics_checksum=$(sha256sum "$metrics_manifest" | awk '{print $1}')
if [ "$metrics_checksum" != "$METRICS_SERVER_MANIFEST_SHA256" ]; then
	echo "metrics-server manifest checksum mismatch" >&2
	exit 1
fi
kubectl apply -f "$metrics_manifest"
metrics_patch='[{"op":"add","path":'
metrics_patch="${metrics_patch}\"/spec/template/spec/containers/0/args/-\","
metrics_patch="${metrics_patch}\"value\":\"--kubelet-insecure-tls\"}]"
kubectl -n kube-system patch deployment metrics-server --type=json \
	-p "$metrics_patch"

kubectl apply -f "$candidate_root/deploy/crd.yaml"
kubectl wait --for=condition=Established \
	crd/kwatchconfigs.kwatch.abahmed.dev --timeout=120s
kubectl create namespace kwatch --dry-run=client -o yaml | kubectl apply -f -
kubectl create secret generic kwatch \
	--namespace kwatch \
	--from-file=config.yaml="$KWATCH_CONFIG_FILE" \
	--from-literal=webhook-url="$receiver_url" \
	--dry-run=client -o yaml | kubectl apply -f -
# Rewrite the image before the first apply so the released image never starts.
# Keep the rewritten manifest out of $ARTIFACTS: it ships the data-less
# license Secret, whose "kind: Secret" line the artifact safety check rejects.
kwatch_manifest=$(mktemp)
image_expr="s#^\([[:space:]]*image:\) ghcr.io/abahmed/kwatch:.*#\1 $KWATCH_IMAGE#"
pull_expr='s#^\([[:space:]]*imagePullPolicy:\) IfNotPresent#\1 Never#'
mkdir -p "$ARTIFACTS"
# The shortened repair thresholds go into the manifest too, so a scenario
# that applies it again changes nothing.
env_expr() {
	printf '/name: %s$/{n;s#value: .*#value: "%s"#;}' "$1" "$2"
}
sed -e "$image_expr" -e "$pull_expr" \
	-e "$(env_expr KWATCH_REPLICA_DISK_REPLACE_AFTER 1m)" \
	-e "$(env_expr KWATCH_REPLICA_FORCE_DELETE true)" \
	-e "$(env_expr KWATCH_REPLICA_FORCE_DELETE_AFTER 1m)" \
	"$candidate_root/deploy/deploy.yaml" >"$kwatch_manifest"
if ! grep -q "image: $KWATCH_IMAGE\$" "$kwatch_manifest" ||
	! grep -q 'imagePullPolicy: Never$' "$kwatch_manifest"; then
	echo "failed to substitute the candidate image into deploy.yaml" >&2
	exit 1
fi
kubectl apply -f "$kwatch_manifest"
# The e2e image is a licensetest build; KWATCH_EDITION_OVERRIDE makes it
# watch the cluster without a license key. The replica repair thresholds are
# shortened to their minimum, one minute, so the repair scenarios finish in
# time (repairAfter in test/e2e/scenarios/replica_disk_build_test.go); force
# delete is off by default and turned on for them.
kubectl --namespace kwatch set env "$kwatch_workload/kwatch" \
	KWATCH_EDITION_OVERRIDE=pro \
	KWATCH_DEBUG_GOROUTINES=true \
	KWATCH_REPLICA_DISK_REPLACE_AFTER=1m \
	KWATCH_REPLICA_FORCE_DELETE=true \
	KWATCH_REPLICA_FORCE_DELETE_AFTER=1m
# KWATCH_VERBOSITY=4 makes Kwatch log every finding and incident membership
# change, which explains an incident that does not resolve.
if [ -n "${KWATCH_VERBOSITY:-}" ]; then
	args_path=/spec/template/spec/containers/0/args
	verbosity_patch="[{\"op\":\"add\",\"path\":\"$args_path\","
	verbosity_patch="$verbosity_patch\"value\":[\"-v=$KWATCH_VERBOSITY\"]}]"
	kubectl --namespace kwatch patch "$kwatch_workload" kwatch --type json \
		-p "$verbosity_patch"
fi
sed "s#kwatch-e2e-receiver:e2e#$receiver_image#g" \
	test/e2e/receiver/deployment.yaml | kubectl apply -f -
kubectl -n kwatch rollout status "$kwatch_workload/kwatch" --timeout=10m
wait "$workload_load_pid"
kubectl -n kube-system rollout status deployment/metrics-server \
	--timeout=5m
kubectl wait --for=condition=Available \
	apiservice/v1beta1.metrics.k8s.io --timeout=5m
kubectl -n kwatch annotate "$kwatch_workload/kwatch" \
		"kwatch.e2e/source-sha=$source_sha" --overwrite
actual_image=$(kubectl -n kwatch get "$kwatch_workload/kwatch" \
		-o jsonpath='{.spec.template.spec.containers[?(@.name=="kwatch")].image}')
if [ "$actual_image" != "$KWATCH_IMAGE" ]; then
	echo "Kwatch image mismatch: expected $KWATCH_IMAGE, got $actual_image" >&2
	exit 1
fi
kubectl -n kwatch-e2e-system rollout status \
	deployment/kwatch-e2e-receiver --timeout=5m

if [ "$install_only" = true ]; then
	cleanup 0
fi
if [ -n "$previous_root" ]; then
	previous_manifests_write
fi
legacy_patch="$candidate_root/deploy/legacy-deployment-patch.yaml"
if [ ! -f "$legacy_patch" ]; then
	legacy_patch=""
fi

scenario_regex="${SCENARIO_REGEX:-TestScenario}"
if [ -n "${SCENARIOS:-}" ]; then
	scenario_regex=""
	old_ifs=$IFS
	IFS=,
	for scenario in $SCENARIOS; do
		case "$scenario" in
		pod.crashloop|pod-crashloop)
			name=TestScenarioPodCrashLoop
			;;
		*)
			name="$scenario"
			;;
		esac
		if [ -n "$scenario_regex" ]; then
			scenario_regex="$scenario_regex|$name"
		else
			scenario_regex="$name"
		fi
	done
	IFS=$old_ifs
fi
# A family comes from the family field of test/e2e/coverage/coverage.yaml,
# so the selection cannot drift from the coverage catalog.
if [ -n "${SCENARIO_FAMILY:-}" ]; then
	scenario_regex=$(family_regex "$SCENARIO_FAMILY")
	if [ -z "$scenario_regex" ]; then
		echo "unknown SCENARIO_FAMILY: $SCENARIO_FAMILY" >&2
		exit 2
	fi
fi

if [ -n "$warm_pid" ]; then
	wait "$warm_pid" || true
	warm_pid=""
fi
diag_sampler &
sampler_pid=$!
set +e
KWATCH_E2E="$KWATCH_E2E" \
	KWATCH_EXTENDED=true \
	KWATCH_IMAGE="$KWATCH_IMAGE" \
	KWATCH_MANIFEST="$kwatch_manifest" \
	KWATCH_LEGACY_PATCH="$legacy_patch" \
	KWATCH_V2_IMAGE="$previous_image" \
	KWATCH_V2_MANIFESTS="$previous_dir" \
	WORKLOAD_IMAGE="$workload_image" \
	SCENARIO_TIMEOUT="${SCENARIO_TIMEOUT:-20m}" \
	SCENARIO_FAMILY="${SCENARIO_FAMILY:-}" \
	SCENARIO_SHARD="${SCENARIO_SHARD:-}" \
	go test -tags=e2e -count=1 -v ./test/e2e/... \
		-timeout "$SUITE_TIMEOUT" \
		-parallel "${SCENARIO_PARALLEL:-10}" \
		-run "$scenario_regex" \
		>"$ARTIFACTS/go-test.log" 2>&1
test_status=$?
set -e
cat "$ARTIFACTS/go-test.log"
# One line per scenario with its result and duration, slowest first; use it
# to update the minutes in test/e2e/coverage/coverage.yaml.
echo "Scenario timings:"
grep -E -- '^--- (PASS|FAIL|SKIP): TestScenario' "$ARTIFACTS/go-test.log" |
	sed -E 's/^--- ([A-Z]+): ([A-Za-z0-9]+) \(([0-9.]+)s\)/\3 \1 \2/' |
	sort -rn | awk '{printf "  %4.0fs %-4s %s\n", $1, $2, $3}' || true
cleanup "$test_status"
