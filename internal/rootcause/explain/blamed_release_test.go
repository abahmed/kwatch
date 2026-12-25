package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// db is scaled to zero a moment after an innocent release of api begins.
// The release comparison is dated at that release, before the scale; the
// crash that follows both is what the scale must precede.
func TestAReleaseComparisonDoesNotDateTheFailure(t *testing.T) {
	db := inventory.CoreID(kube.KindDeployment, "shop", "db")
	api := inventory.CoreID(kube.KindDeployment, "shop", "api")
	app := inventory.CoreID(kube.KindContainer, "shop", "api-1/app")
	created := inventory.Change{Entity: db, At: t0, Created: true}
	scaled := inventory.Change{Entity: db, At: minute(2),
		Fields: []inventory.FieldChange{
			{Path: "spec.replicas", Before: "1", After: "0"}}}
	s := Snapshot{Now: minute(5),
		Findings: map[inventory.EntityID][]detection.Finding{
			api: {{Entity: api, Mode: detection.ModeReleaseRegression,
				Health: detection.Degraded,
				Since:  minute(2).Add(-time.Second)}},
			app: {{Entity: app, Mode: detection.ModeCrashLoop,
				Health: detection.Failing,
				Since:  minute(2).Add(4 * time.Second)}}}}

	got := s.BlamedChanges(Cause{Root: db,
		Covers:  []inventory.EntityID{api, app},
		Changes: []inventory.Change{created, scaled}})

	if len(got) != 2 || !got[1].At.Equal(scaled.At) {
		t.Fatalf("blamed = %v, want the scale to zero too", got)
	}
}

func minute(n int) time.Time { return t0.Add(time.Duration(n) * time.Minute) }
