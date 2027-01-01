#!/usr/bin/env bash
# Writes the question file and its license into a directory. The file comes
# from the first image given that holds exactly the one named in
# internal/question/question.sha256, and otherwise from the package it is
# published in, whose tag is the start of that checksum.
set -euo pipefail

out=${1:?directory to write to}
shift
root=$(cd "$(dirname "$0")/.." && pwd)
sums="$root/internal/question/question.sha256"
package="${QUESTION_PACKAGE:-ghcr.io/kwatch-dev/question}:$(cut -c1-16 "$sums")"
mkdir -p "$out"

for image in "$@" "$package"; do
	docker pull --quiet "$image" >/dev/null 2>&1 || continue
	box=$(docker create "$image" none)
	docker cp "$box:/usr/share/kwatch/question.bin" "$out/question.bin" \
		>/dev/null 2>&1 || true
	docker rm "$box" >/dev/null
	if [ -f "$out/question.bin" ] &&
		sha256sum --check --status "$sums" <"$out/question.bin"; then
		cp "$root/internal/question/MODEL_LICENSE" "$out/LICENSE"
		chmod 0755 "$out"
		chmod 0444 "$out"/*
		echo "took the question file from $image"
		exit 0
	fi
	rm -f "$out/question.bin"
done

echo "no image holds the question file named in $sums; this workflow may" \
	"not read $package" >&2
exit 1
