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
