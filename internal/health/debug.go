//go:build !licensetest

package health

import "net/http"

// registerDebug adds nothing in a release build: the goroutine dump
// exists only in the e2e (licensetest) binary.
func registerDebug(*http.ServeMux) {}
