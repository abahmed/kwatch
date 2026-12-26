//go:build licensetest

package delivery

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/notification"
)

func TestLicenseTestBuildSaysSoInEveryMessage(t *testing.T) {
	alert := prepareIncident(notification.Message{Title: "x",
		Note: "\U0001F7E0 api keeps crashing."}, nil, "", 0)
	for _, text := range []string{
		withBuildNotice("kwatch started"), alert.Note, alert.Short,
	} {
		if !strings.HasSuffix(text, buildNotice) {
			t.Errorf("no test build notice in %q", text)
		}
	}
}
