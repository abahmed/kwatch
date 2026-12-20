package explain

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Kinds of the storage objects a storage error can name as missing.
const (
	kindCSIDriver       inventory.Kind = "csidriver"
	kindSnapshotContent inventory.Kind = "volumesnapshotcontent"
	kindVolumeSnapshot  inventory.Kind = "volumesnapshot"
	snapshotGroup                      = "snapshot.storage.k8s.io"

	// The Secrets Store CSI driver's class, which a pod volume names.
	kindSecretProviderClass inventory.Kind = "secretproviderclass"
	secretsStoreGroup                      = "secrets-store.csi.x-k8s.io"
)

// namedMissing says that an error of one kind of entity names an object
// of another kind, and where. The object is the cause when it does not
// exist.
type namedMissing struct {
	// from is the kind of entity whose error names the object.
	from inventory.Kind
	// pattern finds the name in lower-case error text: group 1.
	pattern *regexp.Regexp
	// group and kind build the missing object, named without a
	// namespace unless namespaced says it lives in the namespace of
	// the entity whose error names it.
	group      string
	kind       inventory.Kind
	namespaced bool
}

// namedMissingTable lists the errors that name a missing storage
// object. The kubelet waits for a volume attachment that a driver
// without a CSIDriver object never gets; the snapshot controller
// reports the content a snapshot names; the Secrets Store driver
// reports a SecretProviderClass it cannot get when it mounts.
var namedMissingTable = []namedMissing{
	{from: kube.KindPod, kind: kindCSIDriver,
		pattern: regexp.MustCompile(
			`volume attachment for driver ([a-z0-9][a-z0-9._-]*)`)},
	{from: kindVolumeSnapshot, group: snapshotGroup,
		kind: kindSnapshotContent,
		pattern: regexp.MustCompile(
			`volumesnapshotcontent "([^"]+)" is missing`)},
	{from: kube.KindPod, group: secretsStoreGroup,
		kind: kindSecretProviderClass, namespaced: true,
		pattern: regexp.MustCompile(`failed to get secretproviderclass ` +
			`[a-z0-9.-]+/([a-z0-9][a-z0-9.-]*), error: .*not found`)},
}

// namedMissingRows say the object an error names, when it does not
// exist, explains the object whose error names it.
var namedMissingRows = []Row{
	{
		Name:   "used-missing",
		Cause:  Side{Kind: kindCSIDriver, Modes: missingOnly},
		Link:   LinkUses,
		Effect: podSide(modeFailedMount, modeFailedAttach),
		Prior:  0.7,
	},
	{
		Name: "used-missing",
		Cause: Side{Group: snapshotGroup, Kind: kindSnapshotContent,
			Modes: missingOnly},
		Link:   LinkUses,
		Effect: Side{Group: snapshotGroup, Kind: kindVolumeSnapshot},
		Prior:  0.8,
	},
	{
		// A pod cannot mount the secrets of a class that does not exist.
		Name: "used-missing",
		Cause: Side{Group: secretsStoreGroup, Kind: kindSecretProviderClass,
			Modes: missingOnly},
		Link:   LinkUses,
		Effect: podSide(modeFailedMount),
		Prior:  0.7,
	},
}

var missingOnly = []detection.Mode{ModeMissing}

// namedMissingHops lead from an entity whose error names a storage
// object that does not exist to that object.
func (v *view) namedMissingHops(id inventory.EntityID) []hop {
	var out []inventory.EntityID
	for _, n := range namedMissingTable {
		if id.Kind != n.from || len(v.s.Findings[id]) == 0 ||
			!v.s.synced(n.kind) {
			continue
		}
		name := firstNameIn(strings.ToLower(v.text(id)), n.pattern)
		if name == "" {
			continue
		}
		namespace := ""
		if n.namespaced {
			namespace = id.Namespace
		}
		target := inventory.NewEntityID(n.group, n.kind, namespace, name)
		if !v.s.Model.Exists(target) {
			out = append(out, target)
		}
	}
	return hopsTo(LinkUses, out...)
}
