package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
)

// pseudoModes are the modes explain reads itself, for candidates that
// have no finding of their own.
var pseudoModes = []detection.Mode{
	ModeChanged, ModeSpecChanged, ModeScaled, ModeCreated, ModeDeleted,
	ModeMissing, ModeRemoved, ModeMembersFailing, ModeRejectsNodes, ModeResolution,
	ModeMetricsUnserved, ModeWebhookTimeout, ModeWebhookCallFailed,
	ModeWebhookInjected,
	ModeEndpointFailing, ModeEndpointSlow, ModeEndpointTLS,
	ModeSharedSignature, ModeMemoryTooLow,
	ModeOwnResolver, ModeOwnResolverUnnamed, ModeCallsUnservedPort,
	ModeVolumeDenied,
	ModeBackendAtZero, ModeStoreRefuses, ModeStoreSays,
	ModeProbeProtocol, ModeMemoryBelowStart,
	ModeProbePortMismatch, ModeStartupBudgetShort, ModeSharedFactor,
	ModeVolumePinned, ModeBlocksCall, ModeBlocksDNS,
	ModeDeniesCall, ModeBackendsFailing,
	ModeBackendChanged, ModeLivenessStartShort, ModeLivenessNeverReady,
	pullAuth, pullRateLimit, pullServer, pullTLS, pullNetwork, pullStatus,
	pullUnexplained, pullSilent, pullRemoved, ModePreempting,
	ModeEphemeralTooLow, ModeMemoryOverRequest,
	ModePodSecurityDenied, ModeLimitRangeDenied, ModePolicyDenied,
	ModeHoldsVolume, ModeProvisionerDown, ModeHidesNotReady,
	ModeRefusesPods,
	ModeProtocolMismatch, ModeNameIsAddress, ModeFamilyMismatch,
	ModeTargetPortUnlistened,
	ModeIsolatesBackend,
	ModeNoStorageClass, modeFailedMount, modeFailedSandbox, modeFailedAttach,
	modeRunContainerError,
	ModeOnlyInjector,
	ModeAgentAbsent, ModeNoPullSecret, ModeDiskHog, ModeMemoryHog,
	ModeResolverDown, ModeNoGrant, ModeRoleShort,
	ModeDependencyUnreachable, ModeBackendsNotReady,
	ModeBackendsSaturated, ModeKeyMissing,
	ModeRenewsNoLeases, ModePullThrottled, ModeWrongType, ModeBoundElsewhere,
	ModeNamedByScheduler, ModeNamedByScheduler + ".PriorityClass",
	ModeNamedByScheduler + ".Owner", ModeNamedByScheduler + ".Claim",
	ModeNamedByScheduler + ".AffinityTarget",
	ModeNamedByScheduler + ".Spread",
	ModeNamedByScheduler + ".PinnedNode",
	ModeNamedByScheduler + ".ScarceNode",
	ModeNamedByScheduler + ".CordonedNode",
	ModeNamedByScheduler + ".DownNode",
	ModeClassRejects, ModeClaimPinsVolume,
	ModeSelectedNodeGone, ModeEndedPods, ModeKubeletSilent,
	ModeOwnInvalidSetting, ModeOwnPortInUse, ModeOwnSchema,
	ModeOwnLibrary, ModeOwnUnservedAPI, ModeOwnBinary, ModeOwnThreads,
	ModeOwnDataFiles, ModeOwnClusterState, ModeOwnRootImage,
	ModeOwnMountShare, ModeOwnMissingConfig, ModeOwnMissingImage,
	ModeOwnMissingCommand, ModeOwnCode, ModeOwnImagePlatform, ModeOwnSeccomp,
	ModeEndpointStopped, ModeEgressDown, ModeBackendRejects,
	ModeDisrupts,
	ModeFillsPodSlots, ModeLoadedByRestart,
}

// TestTableModesAreKnown checks every mode a row names is one some
// finding or pseudo mode can carry, so a misspelt mode fails here
// instead of silently matching nothing.
func TestTableModesAreKnown(t *testing.T) {
	for _, row := range Table() {
		for _, side := range []Side{row.Cause, row.Effect} {
			modes := append(append([]detection.Mode(nil),
				side.Modes...), side.NotModes...)
			for _, mode := range modes {
				if !detection.KnownMode(mode) && !isPseudo(mode) {
					t.Errorf("row %s names unknown mode %q", row.Name, mode)
				}
			}
		}
	}
}

func TestTableModeCheckCatchesTypos(t *testing.T) {
	for _, typo := range []detection.Mode{"CrashLop", "Changd", "Image"} {
		if detection.KnownMode(typo) || isPseudo(typo) {
			t.Errorf("%q passes the mode check", typo)
		}
	}
}

// isPseudo reports whether mode is a pseudo mode or a family of one.
func isPseudo(mode detection.Mode) bool {
	if mode.Within(ModeHolds) {
		return true
	}
	for _, pseudo := range pseudoModes {
		if pseudo.Within(mode) {
			return true
		}
	}
	return false
}
