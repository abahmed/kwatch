#!/usr/bin/env bash
# Starts the private workflow that hands out the question file, waits for it,
# and puts the file into the directory given, with its license. Stops unless
# the file is exactly the one named in internal/question/question.sha256.
# The token needs Actions read and write on that repository, nothing else.
set -euo pipefail

out=${1:?directory to write to}
repo=${QUESTION_REPO:-kwatch-dev/atlas}
root=$(cd "$(dirname "$0")/.." && pwd)
request="${GITHUB_RUN_ID:-local}-${GITHUB_RUN_ATTEMPT:-1}-$RANDOM"

gh workflow run handout.yml --repo "$repo" --ref main -f "request=$request"

run=""
for _ in $(seq 1 30); do
	run=$(gh run list --repo "$repo" --workflow handout.yml --limit 20 \
		--json databaseId,displayTitle \
		--jq ".[] | select(.displayTitle == \"handout $request\") | .databaseId")
	[ -n "$run" ] && break
	sleep 4
done
if [ -z "$run" ]; then
	echo "the question file workflow did not start" >&2
	exit 1
fi

timeout 600 gh run watch "$run" --repo "$repo" --exit-status --interval 10 \
	>/dev/null

mkdir -p "$out"
gh run download "$run" --repo "$repo" --name question --dir "$out"
sha256sum --check "$root/internal/question/question.sha256" \
	<"$out/question.bin"
cp "$root/internal/question/MODEL_LICENSE" "$out/LICENSE"
chmod 0755 "$out"
chmod 0444 "$out"/*
