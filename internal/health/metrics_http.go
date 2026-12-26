package health

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/abahmed/kwatch/internal/metrics"
)

// metricsHandler serves the default registry.
func (h *HealthServer) metricsHandler() http.Handler {
	served := metrics.DefaultRegistry().Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.metricsAuthorized(r) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		served.ServeHTTP(w, r)
	})
}

// metricsAuthorized reports whether r may read /metrics. Without a
// configured token every request may. The comparison hashes both sides
// so it runs in constant time whatever their lengths.
func (h *HealthServer) metricsAuthorized(r *http.Request) bool {
	if h.metricsToken == "" {
		return true
	}
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return false
	}
	a := sha256.Sum256([]byte(strings.TrimSpace(got)))
	b := sha256.Sum256([]byte(h.metricsToken))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}
