//go:build !licensetest

package app

// watchOverride lets a test build watch without a license. A release has
// no such way.
func watchOverride() bool { return false }
