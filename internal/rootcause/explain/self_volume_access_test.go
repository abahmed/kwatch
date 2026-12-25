package explain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// deniedFile crashes a workload that keeps data on /data with line.
func deniedFile(f *fixture, line string) inventory.EntityID {
	container := containerOf(f.workload("shop", "db", 1)[0])
	f.observe(container, map[string]inventory.Value{
		kube.AttrDataMounts:    inventory.Text("/data"),
		kube.AttrRunsAs:        inventory.Text("user 999 and no fsGroup"),
		kube.AttrLastErrorLine: inventory.Text(line),
	})
	f.fail(container, "CrashLoop", failingH, 2, line)
	return container
}

func TestVolumeDeniedNeedsAPathOnTheVolume(t *testing.T) {
	for line, want := range map[string]bool{
		"open /data/lock: permission denied":                       true,
		"mkdir: can't create directory '/data': Permission denied": true,
		"open /etc/app/key: permission denied":                     false,
		"open /database/x: permission denied":                      false,
		"can't open dump.rdb: Permission denied":                   false,
		"open /data/lock: no such file or directory":               false,
	} {
		f := newFixture(t)
		failed := deniedFile(f, line)
		c, _ := f.explain().CauseOf(failed)
		assert.Equal(t, want, c.Row == RuleVolumeDenied, line)
	}
}
