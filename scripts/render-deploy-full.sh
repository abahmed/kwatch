#!/bin/sh
# Renders the chart with rbac.mode=full to the given path (default
# deploy/deploy-full.yaml): the release's full-access manifest.
set -eu

root_dir=$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)
cd "$root_dir"
out=${1:-deploy/deploy-full.yaml}
helm template kwatch deploy/chart --namespace kwatch \
	--set rbac.mode=full >"$out"
