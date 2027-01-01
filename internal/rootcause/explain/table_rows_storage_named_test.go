package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var namedStorageRowCases = []rowCase{
	{row: "used-missing", want: "csidriver//hostpath.csi.example.com",
		build: func(f *fixture) inventory.EntityID {
			pods := f.workload("shop", "db", 1)
			f.fail(pods[0], modeFailedMount, failingH, 2,
				"MountVolume.WaitForAttach failed: waiting for a volume "+
					"attachment for driver hostpath.csi.example.com: not found")
			return pods[0]
		}},
	{row: "used-missing",
		want: "volumesnapshotcontent.snapshot.storage.k8s.io//imported",
		build: func(f *fixture) inventory.EntityID {
			snap := inventory.NewEntityID(snapshotGroup, kindVolumeSnapshot,
				"shop", "restored")
			f.add(snap)
			f.fail(snap, "SnapshotContentMissing", failingH, 2,
				"VolumeSnapshotContent \"imported\" is missing")
			return snap
		}},
	{row: "used-missing",
		want: "secretproviderclass.secrets-store.csi.x-k8s.io/shop/azure-kv",
		build: func(f *fixture) inventory.EntityID {
			f.add(inventory.CoreID(kube.KindNode, "", "n1"))
			pods := f.workload("shop", "db", 1)
			f.fail(pods[0], modeFailedMount, failingH, 2,
				"MountVolume.SetUp failed for volume \"secrets\" : rpc "+
					"error: code = Unknown desc = failed to get "+
					"secretproviderclass shop/azure-kv, error: "+
					"SecretProviderClass.secrets-store.csi.x-k8s.io "+
					"\"azure-kv\" not found")
			return pods[0]
		}},
	{row: RuleAttacherDown, want: "deployment/kube-system/ebs-csi",
		build: func(f *fixture) inventory.EntityID {
			ctl := f.workload("kube-system", "ebs-csi", 1)
			f.observe(inventory.CoreID(kube.KindDeployment, "kube-system",
				"ebs-csi"), map[string]inventory.Value{
				kube.AttrReadyReplicas: inventory.Number(0)})
			f.fail(ctl[0], "NotReady", failingH, 1, "not ready")
			pods := f.workload("shop", "db", 1)
			f.fail(pods[0], modeFailedAttach, failingH, 2,
				"AttachVolume.Attach failed: timed out waiting for "+
					"external-attacher of ebs.csi.example.com CSI driver")
			return pods[0]
		}},
	{row: RuleClaimRestoresFromSnapshot,
		want: "persistentvolumeclaim/shop/data",
		build: func(f *fixture) inventory.EntityID {
			claim := inventory.CoreID(kube.KindPVC, "shop", "data")
			f.observe(claim, map[string]inventory.Value{
				kube.AttrRestoreSnapshot: inventory.Text("nightly"),
				kube.AttrPhase:           inventory.Text("Pending")})
			snap := inventory.NewEntityID(snapshotGroup, kindVolumeSnapshot,
				"shop", "nightly")
			f.observe(snap, map[string]inventory.Value{
				kube.AttrFinalizers: inventory.Text("snapshot.storage." +
					"kubernetes.io/" + sourceProtection)})
			f.fail(snap, "StuckDeleting", failingH, 1,
				"Deletion is blocked by finalizers")
			return snap
		}},
	{row: RuleClaimSelectedNodeGone,
		want: "persistentvolumeclaim/shop/data",
		build: func(f *fixture) inventory.EntityID {
			return selectedNodeCase(f, "n9")
		}},
}

// selectedNodeCase has a pending claim that names selected, and a pod
// that waits for it.
func selectedNodeCase(f *fixture, selected string) inventory.EntityID {
	f.add(inventory.CoreID(kube.KindNode, "", "n1"))
	claim := inventory.CoreID(kube.KindPVC, "shop", "data")
	f.observe(claim, map[string]inventory.Value{
		kube.AttrPhase:        inventory.Text("Pending"),
		kube.AttrSelectedNode: inventory.Text(selected)})
	pods := f.workload("shop", "db", 1)
	f.relate(pods[0], inventory.Mounts, claim)
	f.fail(pods[0], "Unschedulable", failingH, 2,
		"0/1 nodes are available: 1 node(s) didn't find available "+
			"persistent volumes to bind.")
	return pods[0]
}

// TestSelectedNodeThatExistsIsNotBlamed: a claim waiting on a node that
// is in the cluster is only waiting.
func TestSelectedNodeThatExistsIsNotBlamed(t *testing.T) {
	f := newFixture(t)
	effect := selectedNodeCase(f, "n1")
	if c, ok := f.explain().CauseOf(effect); ok &&
		c.Row == RuleClaimSelectedNodeGone {
		t.Fatalf("blamed %s for a node that exists", c.Root)
	}
}

// TestSecretProviderClassIsBlamedOnlyWhenItIsMissing: a class that exists,
// or a mount error that is not "not found", is not the cause.
func TestSecretProviderClassIsBlamedOnlyWhenItIsMissing(t *testing.T) {
	class := inventory.NewEntityID(secretsStoreGroup,
		kindSecretProviderClass, "shop", "azure-kv")
	tests := []struct {
		name    string
		present bool
		text    string
	}{
		{"the class exists", true, "failed to get secretproviderclass " +
			"shop/azure-kv, error: not found"},
		{"another error", false, "failed to get secretproviderclass " +
			"shop/azure-kv, error: forbidden"},
		{"another message", false, "mount failed: timeout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			if tt.present {
				f.add(class)
			}
			pods := f.workload("shop", "db", 1)
			f.fail(pods[0], modeFailedMount, failingH, 2, tt.text)

			if c, ok := f.explain().CauseOf(pods[0]); ok &&
				c.Root == class {
				t.Fatalf("blamed %s: %v", c.Root, c.Contributions)
			}
		})
	}
}
