package app

import (
	"context"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
)

func TestDashboardDetailKeepsStepsWithoutTheRunbook(t *testing.T) {
	const runbook = "https://runbooks.example.com/crash"
	const logs = "kubectl -n shop logs deploy/service-a"
	m := notification.Message{Title: "service-a is crash looping",
		Steps: []notification.Step{
			{Text: "Runbook for CrashLoop: " + runbook},
			{Text: "Read the logs:", Command: logs},
			{Text: "Rotate it", Command: "curl -H " +
				"'Authorization: Bearer abcdefghijklmnop1234'"},
		}}
	d := dashboardDetail(incident.Decision{}, m, time.Time{})
	if d.Headline != m.Title || d.DocsLink != runbook {
		t.Fatalf("detail = %+v", d)
	}
	if len(d.Steps) != 2 || d.Steps[0].Command != logs {
		t.Fatalf("steps = %+v", d.Steps)
	}
	if d.Steps[1].Command == m.Steps[2].Command {
		t.Fatalf("a secret in a command was kept: %q", d.Steps[1].Command)
	}
}

func TestNewDashboardServerOnlyWhenEnabled(t *testing.T) {
	now := clock.Func(func() time.Time { return time.Unix(0, 0) })
	cfg := config.DefaultConfig()
	if newDashboardServer(context.Background(),
		config.CompileRuntimeConfig(cfg), nil, now) != nil {
		t.Fatal("a disabled dashboard was built")
	}
	cfg.Dashboard.Enabled = true
	runtime := config.CompileRuntimeConfig(cfg)
	t.Setenv(dashboardPasswordEnv, "pw")
	t.Setenv(dashboardDeploymentEnv, "kwatch-prod")
	if newDashboardServer(context.Background(), runtime, nil, now) == nil {
		t.Fatal("an enabled dashboard built nothing")
	}
}
