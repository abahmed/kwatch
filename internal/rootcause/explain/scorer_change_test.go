package explain

import "testing"

func TestScoreChangeRewardsRecentChanges(t *testing.T) {
	for _, tc := range []struct {
		name  string
		paths []string
		want  float64
	}{
		{"kubelet upgraded before the failures",
			[]string{"status.nodeInfo.kubeletVersion"}, ChangeWeight},
		{"taint of a failing node", []string{"spec.taints"}, 0},
		{"replica count only", []string{"spec.replicas"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			node, pods := nodeWithPods(f, 2, "api")
			f.fail(node, "NotReady", failingH, 1, "")
			f.change(node, 1, tc.paths...)
			for _, pod := range pods {
				f.fail(pod, "NotReady", failingH, 2, "")
			}
			requireWeight(t, scoreOf(t, f, node, scoreChange), tc.want)
		})
	}
}
