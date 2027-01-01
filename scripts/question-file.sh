#!/usr/bin/env bash
# Writes the question file and its license into a directory. The file comes
# from the first image given that holds exactly the one named in
# internal/question/question.sha256, and otherwise from the private
# repository that publishes it, which QUESTION_TOKEN must be able to read.
set -euo pipefail

out=${1:?directory to write to}
shift
root=$(cd "$(dirname "$0")/.." && pwd)
sums="$root/internal/question/question.sha256"
source="${QUESTION_REPO:-kwatch-dev/atlas}"
file="$out/question.bin"
mkdir -p "$out"

# Ends the script when the file is the one named in the checksum.
finish_if_right() {
	if [ -f "$file" ] && sha256sum --check --status "$sums" <"$file"; then
		cp "$root/internal/question/MODEL_LICENSE" "$out/LICENSE"
		chmod 0755 "$out"
		chmod 0444 "$out"/*
		echo "took the question file from $1"
		exit 0
	fi
	rm -f "$file"
}

for image in "$@"; do
	docker pull --quiet "$image" >/dev/null 2>&1 || continue
	box=$(docker create "$image" none)
	docker cp "$box:/usr/share/kwatch/question.bin" "$file" \
		>/dev/null 2>&1 || true
	docker rm "$box" >/dev/null
	finish_if_right "$image"
done

if [ -n "${QUESTION_TOKEN:-}" ]; then
	digest="sha256:$(cut -d' ' -f1 "$sums")"
	asset=$(GH_TOKEN=$QUESTION_TOKEN gh api "repos/$source/releases" \
		--jq ".[].assets[] | select(.digest == \"$digest\") | .id" |
		head -n 1) || asset=""
	# A failed download names a signed link to the file, which must not reach
	# a public log, so its message is dropped.
	for try in 1 2 3 4; do
		[ -n "$asset" ] || break
		GH_TOKEN=$QUESTION_TOKEN gh api "repos/$source/releases/assets/$asset" \
			--header "Accept: application/octet-stream" >"$file" 2>/dev/null || true
		finish_if_right "$source"
		echo "download $try of the question file failed" >&2
		sleep 5
	done
fi

echo "no image or release holds the question file named in $sums;" \
	"QUESTION_TOKEN must be able to read $source" >&2
exit 1
