#!/usr/bin/env bash
# Rewrite the release-specific Artifact Hub annotations in Chart.yaml:
#   artifacthub.io/changes  one entry per commit since the previous tag
#   artifacthub.io/images   the image that matches this release
#
# Usage: artifacthub-annotations.sh CHART_YAML VERSION RANGE
# RANGE is a git revision range such as v1.4.0..abc1234. The commit
# subject becomes the description; a leading emoji picks the kind.
set -euo pipefail

chart=${1:?chart file}
version=${2:?version}
range=${3:?git range}

entries=$(mktemp)
trap 'rm -f "$entries"' EXIT

git log --no-merges --max-count=200 --format='%s' "$range" | while IFS= read -r subject; do
  case "$subject" in chore:*|"") continue ;; esac
  case "$subject" in
    🐛*|🩹*|🚑*) kind=fixed ;;
    ✨*|🚀*|🎉*|🧠*|🔎*) kind=added ;;
    🔒*|🔐*|🛡*) kind=security ;;
    🔥*|🗑*) kind=removed ;;
    ⚠*) kind=deprecated ;;
    *) kind=changed ;;
  esac
  # Drop the emoji and the trailing PR number; keep it plain and quoted.
  text=$(printf '%s' "$subject" | sed -E 's/^[^[:alnum:]]+//; s/ \(#[0-9]+\)$//')
  text=${text//\\/\\\\}
  text=${text//\"/\\\"}
  [ -n "$text" ] || continue
  printf '    - kind: %s\n      description: "%s"\n' "$kind" "$text" >> "$entries"
done

# Cap the list (two lines an entry): a missing previous tag makes the
# range the whole history.
max_entries=20
capped=$(mktemp)
head -n $((max_entries * 2)) "$entries" > "$capped"
cat "$capped" > "$entries"
rm -f "$capped"

if [ ! -s "$entries" ]; then
  printf '    - kind: changed\n      description: "Maintenance release."\n' > "$entries"
fi

out=$(mktemp)
awk -v entries="$entries" -v image="ghcr.io/abahmed/kwatch:${version}" '
  function emit_block(   line) {
    while ((getline line < entries) > 0) print line
    close(entries)
  }
  /^  artifacthub.io\/changes:/ {
    print "  artifacthub.io/changes: |"; emit_block(); skip = 1; next
  }
  /^  artifacthub.io\/images:/ {
    print "  artifacthub.io/images: |"
    print "    - name: kwatch"
    print "      image: " image
    skip = 1; next
  }
  skip && /^    / { next }
  { skip = 0; print }
' "$chart" > "$out"
cat "$out" > "$chart"
rm -f "$out"
