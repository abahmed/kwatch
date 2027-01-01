package app

import "testing"

func TestDashboardKindFollowsThePod(t *testing.T) {
	t.Setenv("POD_NAME", "kwatch-1")
	t.Setenv(podIndexEnv, "1")
	t.Setenv(podRevisionEnv, "")
	if got := dashboardKind(); got != "statefulset" {
		t.Fatalf("StatefulSet pod: kind = %q", got)
	}
	// The legacy Deployment seat sets the variables empty.
	t.Setenv("POD_NAME", "kwatch-7d9f8c6b5-x2k4p")
	t.Setenv(podIndexEnv, "")
	if got := dashboardKind(); got != "deploy" {
		t.Fatalf("Deployment pod: kind = %q", got)
	}
}
