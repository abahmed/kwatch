package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// People were told that the runs cannot pull their image: that none has
// succeeded for three runs is the same story. Alone, it is news.
func TestNoRecentSuccessRepeatsAFailurePeopleWereTold(t *testing.T) {
	cron := inventory.CoreID(kube.KindCronJob, "ops", "report")
	run := kube.ContainerID("ops", "report-1", "app")
	stale := sig(cron, reasons.CronJobNoRecentSuccess, detection.Info)
	pull := sig(run, reasons.ImagePullBackOff, detection.Warning)
	p := &Incident{Root: cron, Members: map[detection.Key]detection.Finding{
		stale.Key(): stale}}

	assert.False(t, restated(p, reasons.CronJobNoRecentSuccess))
	p.Members[pull.Key()] = pull
	assert.True(t, restated(p, reasons.CronJobNoRecentSuccess))
}
