package pipeline

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification/compose"
)

// Writing an incident's steps never asks for the dashboard address: the
// answer can wait for a list only the engine's own loop applies.
func TestProblemStepsNeverAskForTheDashboard(t *testing.T) {
	w := compose.NewWriter("", nil)
	w.Dashboard = func() string {
		t.Error("the dashboard address was asked for")
		return ""
	}
	a := &announcer{messages: w}
	a.problemSteps(incident.Incident{ID: "inc-1"}, time.Now())
}
