#!/bin/sh
# Run one shard of `make scenarios-gate`. CI runs every shard in parallel:
#   gates                          the alert-quality gates, without -race:
#                                  their long serial replays are 5-10x
#                                  slower under the race detector
#   weights                        the same engine with shaken weights, one
#                                  measure over many replays: without -race
#                                  for the same reason
#   robustness-1 to robustness-4   a quarter of the scenarios each
#   long                           the slowest of the other tests
#   rest                           all tests no other shard runs, so a new
#                                  test always runs somewhere
set -eu

gates='TestScorecardGates'
weights='TestShakenWeightsRarelyChangeTheCause'
robustness='TestDegradedInputsStayHonest|TestMetamorphic'
robustness="$robustness|TestMissingEvidenceNeverStatesAWrongRoot"
robustness="$robustness|TestScenarioRestoreParity"
long='TestStillFailingStaysQuiet|TestRuleCoverageGaps'
long="$long|TestMessageInvariants"

shard=${1:-}
race=-race
option=-run
case "$shard" in
gates)
	race=
	tests=$gates
	;;
weights)
	race=
	tests=$weights
	;;
robustness-[1-4])
	KWATCH_SCENARIO_SHARD="${shard#robustness-}/4"
	export KWATCH_SCENARIO_SHARD
	tests=$robustness
	;;
long)
	tests=$long
	;;
rest)
	option=-skip
	tests="$gates|$weights|$robustness|$long"
	;;
*)
	echo "usage: $0 gates|weights|robustness-1..4|long|rest" >&2
	exit 2
	;;
esac

report=${ALERT_QUALITY_REPORT:-_output/alert-quality.md}
mkdir -p "$(dirname "$report")"
KWATCH_SCORECARD_GATE=1
KWATCH_SCORECARD_REPORT="$PWD/$report"
export KWATCH_SCORECARD_GATE KWATCH_SCORECARD_REPORT

# $race is empty for some shards and must then be no argument at all.
# shellcheck disable=SC2086
exec go test $race -count=1 -timeout "${SCENARIOS_TIMEOUT:-50m}" \
	"$option" "^($tests)\$" ./internal/scenarios/
