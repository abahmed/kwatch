#!/usr/bin/env bash
# Takes the question file out of an image already published, when it is the
# one named in internal/question/question.sha256. Prints found=true or
# found=false; only a changed file has to come from its own repository.
set -euo pipefail

out=${1:?directory to write to}
shift
root=$(cd "$(dirname "$0")/.." && pwd)
mkdir -p "$out"

for image in "$@"; do
	docker pull --quiet "$image" >/dev/null 2>&1 || continue
	box=$(docker create "$image")
	docker cp "$box:/usr/share/kwatch/question.bin" "$out/question.bin" \
		>/dev/null 2>&1 || true
	docker rm "$box" >/dev/null
	if [ -f "$out/question.bin" ] &&
		sha256sum --check --status "$root/internal/question/question.sha256" \
			<"$out/question.bin"; then
		cp "$root/internal/question/MODEL_LICENSE" "$out/LICENSE"
		chmod 0755 "$out"
		chmod 0444 "$out"/*
		echo "the question file is unchanged since $image" >&2
		echo "found=true"
		exit 0
	fi
	rm -f "$out/question.bin"
done
echo "found=false"
