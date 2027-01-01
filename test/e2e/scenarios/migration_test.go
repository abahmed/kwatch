//go:build e2e

package scenarios

import (
	"testing"

	"github.com/abahmed/kwatch/test/e2e/harness"
)

// The migration scenarios start from the v2.0 release manifests and run
// the documented kubectl steps to the StatefulSet. An incident announced
// before the move stays told once, the move itself is not news, and the
// new install detects as before. They need the v2.0 release (see
// StartMigration) and skip without it.

// TestScenarioMigrationFromV2Single moves a v2.0 install without standbys:
// the Deployment first serves its state on the new image, one StatefulSet
// replica copies it, and the Deployment hands the Lease over as it goes.
func TestScenarioMigrationFromV2Single(t *testing.T) {
	inNamespaceAlone(t, "lifecycle.migration-v2-single", func(s *Scenario) {
		m := s.StartMigration()
		m.InstallPrevious(false)
		sent := s.AnnounceBeforeMigration("before-single")

		replicas := m.Migrate()
		if replicas != 1 {
			t.Fatalf("the steps chose %d replicas, want 1", replicas)
		}
		m.ExpectMigrated(replicas)
		s.ExpectMigrationSilent(sent)
		s.CreateDeployment("after-single", "crash")
		s.ExpectIncident("after-single", "CrashLoopBackOff", 0)
	})
}

// TestScenarioMigrationFromV2Standby moves a v2.0 install with one standby
// while the standby, not the Deployment, holds the Lease, as after any
// handover. The StatefulSet gets two replicas and the lead moves to one of
// them when the v2.0 standby goes.
func TestScenarioMigrationFromV2Standby(t *testing.T) {
	inNamespaceAlone(t, "lifecycle.migration-v2-standby",
		func(s *Scenario) {
			m := s.StartMigration()
			m.InstallPrevious(true)
			sent := s.AnnounceBeforeMigration("before-standby")
			m.MoveLeadToLegacyStandby()

			replicas := m.Migrate()
			if replicas != 2 {
				t.Fatalf("the steps chose %d replicas, want 2", replicas)
			}
			m.ExpectMigrated(replicas)
			s.ExpectStandbys(1, 1)
			s.ExpectMigrationSilent(sent)
			s.CreateDeployment("after-standby", "crash")
			s.ExpectIncident("after-standby", "CrashLoopBackOff", 0)
		})
}

// ExpectMigrationSilent checks that the move told nothing: the incident
// from before was delivered once, Kwatch announced nothing about its own
// namespace, and it is healthy.
func (s *Scenario) ExpectMigrationSilent(before harness.DeliveryMatch) {
	s.T.Helper()
	s.ExpectDeliveries(before, 1)
	s.ExpectNoKwatchIncident()
	s.ExpectKwatchHealthy()
}
