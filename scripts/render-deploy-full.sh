#!/bin/sh
# Renders the chart with rbac.mode=full to the given path (default
# deploy/deploy-full.yaml): the release's full-access manifest. Like
# deploy.yaml it reads the key from the Secret kwatch-license, which the
# installer creates after it ran the license check itself, and its
# StatefulSet sets no replicas, so kubectl scale survives kubectl apply.
set -eu

root_dir=$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)
cd "$root_dir"
out=${1:-deploy/deploy-full.yaml}
helm template kwatch deploy/chart --namespace kwatch \
	--set rbac.mode=full --set license.instanceSecret=true \
	--set replicas=null >"$out"
