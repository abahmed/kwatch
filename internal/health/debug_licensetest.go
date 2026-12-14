//go:build licensetest

package health

import (
	"net/http"
	"os"
	"runtime/pprof"
)

// registerDebug serves a read-only goroutine dump at /debug/goroutines
// when KWATCH_DEBUG_GOROUTINES=true. Only binaries built with the
// licensetest tag (the e2e image) contain it, and it is off unless the
// variable is set, so it helps find where a stalled run stopped.
func registerDebug(mux *http.ServeMux) {
	if os.Getenv("KWATCH_DEBUG_GOROUTINES") != "true" {
		return
	}
	mux.HandleFunc("/debug/goroutines", debugGoroutines)
}

func debugGoroutines(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = pprof.Lookup("goroutine").WriteTo(w, 2)
}
