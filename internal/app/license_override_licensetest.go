//go:build licensetest

package app

import "os"

// watchOverride lets a test build watch without a license when
// KWATCH_EDITION_OVERRIDE=pro. Only binaries built with the licensetest
// tag read it.
func watchOverride() bool {
	return os.Getenv("KWATCH_EDITION_OVERRIDE") == "pro"
}
