package app

import (
	"slices"
	"testing"

	"github.com/abahmed/kwatch/internal/alertmanager"
	"github.com/abahmed/kwatch/internal/config"
)

// The config check warns about label keys with its own list of fields;
// it must be the receiver's list.
func TestAlertmanagerFieldListsAgree(t *testing.T) {
	if !slices.Equal(config.AlertmanagerFields, alertmanager.Fields) {
		t.Fatalf("config %v receiver %v", config.AlertmanagerFields,
			alertmanager.Fields)
	}
}

func TestCommunityEditionSaysAlertmanagerNeedsPro(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Alertmanager.Enabled = true
	lines := CLIEdition{}.Notices(cfg)
	found := false
	for _, l := range lines {
		found = found || l == alertmanagerProLine
	}
	if !found {
		t.Fatalf("notices: %v", lines)
	}
	cfg.Alertmanager.Enabled = false
	for _, l := range (CLIEdition{}).Notices(cfg) {
		if l == alertmanagerProLine {
			t.Fatal("notice shown while the receiver is off")
		}
	}
}
