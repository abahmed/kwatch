//go:build licensetest

package delivery

// buildNotice ends every message of a test build, so its messages are
// never taken for those of a release.
const buildNotice = "(Sent by a test build of kwatch.)"
