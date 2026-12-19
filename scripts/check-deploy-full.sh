#!/bin/sh
# Fails when deploy/deploy-full.yaml is not what the chart renders with
# rbac.mode=full. Run scripts/render-deploy-full.sh to refresh it.
set -eu

root_dir=$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)
cd "$root_dir"
if ! command -v helm >/dev/null 2>&1; then
	if [ "${CI:-}" = true ]; then
		echo "deploy-full: helm is required in CI" >&2
		exit 1
	fi
	echo "deploy-full: SKIP (helm is not installed)"
	exit 0
fi
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM
./scripts/render-deploy-full.sh "$tmp/deploy-full.yaml"
if ! cmp -s deploy/deploy-full.yaml "$tmp/deploy-full.yaml"; then
	echo "deploy-full: deploy/deploy-full.yaml is stale;" \
		"run ./scripts/render-deploy-full.sh" >&2
	exit 1
fi
echo "deploy-full: PASS"
