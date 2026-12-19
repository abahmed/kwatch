package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// absentDriverCase runs the plugin of ebs.csi.example.com on n1 and n2
// but not on n3, where a pod cannot mount a volume because mountError.
// It returns the pod.
func absentDriverCase(f *fixture, mountError string) inventory.EntityID {
	nodes := f.nodes("zone-a", "n1", "n2", "n3")
	ds := inventory.CoreID(kube.KindDaemonSet, "kube-system", "plugin")
	f.add(ds)
	driverPod(f, ds, "plugin-n1", nodes[0], "ebs.csi.example.com")
	driverPod(f, ds, "plugin-n2", nodes[1], "ebs.csi.example.com")
	pod := f.workload("shop", "api", 1, nodes[2])[0]
	f.fail(pod, modeFailedMount, failingH, 2, mountError)
	return pod
}

// The driver the kubelet's mount error names is the one the absent
// plugin registers: the error names what the agent does.
func TestMountErrorNamingTheDriverBacksThePlugin(t *testing.T) {
	f := newFixture(t)
	pod := absentDriverCase(f, csiMissing)

	c := requireCause(t, f.explain(), pod, "daemonset/kube-system/plugin")
	for _, contribution := range c.Contributions {
		if contribution.Code == rootcause.ProofErrorsName {
			return
		}
	}
	t.Fatalf("the named driver backs nothing: %+v", c.Contributions)
}

// An error naming another driver, or none, names nothing the plugin
// does.
func TestOtherDriverDoesNotNameThePlugin(t *testing.T) {
	for _, text := range []string{"", "driver name nfs.csi.example.com " +
		"not found in the list of registered CSI drivers"} {
		f := newFixture(t)
		pod := absentDriverCase(f, text)
		v := newView(f.snapshot())
		ds := inventory.CoreID(kube.KindDaemonSet, "kube-system", "plugin")
		if v.errorNamesDriver(ds, pod) {
			t.Fatalf("%q names the plugin", text)
		}
	}
}
