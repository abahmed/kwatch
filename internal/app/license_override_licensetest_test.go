//go:build licensetest

package app

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/license"
)

func TestLicenseTestBuildWatchesWithoutAKeyWhenAsked(t *testing.T) {
	none := license.Status{State: license.StateNoKey}
	t.Setenv("KWATCH_EDITION_OVERRIDE", "pro")
	assert.True(t, mayWatch(none))
	t.Setenv("KWATCH_EDITION_OVERRIDE", "")
	assert.False(t, mayWatch(none))
}
