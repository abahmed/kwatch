#!/bin/sh
# Run one shard of `make scenarios-gate`. CI runs every shard in parallel:
#   gates                          the alert-quality gates, without -race:
#                                  their long serial replays are 5-10x
#                                  slower under the race detector
#   weights                        the same engine with shaken weights, one
#                                  measure over many replays, and every
#                                  cached solve against a full one
#                                  (KWATCH_INCREMENTAL_CHECK): without
#                                  -race for the same reason
#   robustness-1 to robustness-4   a quarter of the scenarios each
#   rules                          the tests that read which rules fired:
#                                  they share one replay of the library
#   staging                        long clusters: the staging day, repeated
#                                  restarts, and the generated scenarios
#   long                           hours of a failure that goes on
#   rest                           all tests no other shard runs, so a new
#                                  test always runs somewhere. They share
#                                  the replays of the committed scenarios,
#                                  so splitting them would replay twice
set -eu

gates='TestScorecardGates'
weights='TestShakenWeightsRarelyChangeTheCause'
weights="$weights|TestIncrementalSolveMatchesFullSolve"
robustness='TestDegradedInputsStayHonest|TestMetamorphic'
robustness="$robustness|TestMissingEvidenceNeverStatesAWrongRoot"
robustness="$robustness|TestScenarioRestoreParity"
rules='TestRuleCoverageGaps|TestRuleMetadata|TestRuleShadowingTable'
rules="$rules|TestRuleSignatures"
staging='TestStagingDay.*|TestStagingSlotsDependOnTheNameOnly'
staging="$staging|TestStuckDeletionStaysQuietAcrossRestarts"
staging="$staging|TestCompoundFailuresKeepTheirOwnCauses"
staging="$staging|TestScenarioFixtures"
long='TestStillFailingStaysQuiet'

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
	KWATCH_INCREMENTAL_CHECK=1
	export KWATCH_INCREMENTAL_CHECK
	;;
robustness-[1-4])
	KWATCH_SCENARIO_SHARD="${shard#robustness-}/4"
	export KWATCH_SCENARIO_SHARD
	tests=$robustness
	;;
rules)
	tests=$rules
	;;
staging)
	tests=$staging
	;;
long)
	tests=$long
	;;
rest)
	option=-skip
	tests="$gates|$weights|$robustness|$rules|$staging|$long"
	;;
*)
	echo "usage: $0 gates|weights|robustness-1..4|rules|staging|long|rest" >&2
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
