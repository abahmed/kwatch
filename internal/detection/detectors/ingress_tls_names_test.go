package detectors

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestCertCovers(t *testing.T) {
	for _, c := range []struct {
		names, host string
		want        bool
	}{
		{"old.example.test", "shop.example.test", false},
		{"shop.example.test", "Shop.example.test", true},
		{"*.example.test", "shop.example.test", true},
		{"*.example.test", "a.shop.example.test", false},
		{"*.example.test", "example.test", false},
		{"api.example.test,shop.example.test", "shop.example.test", true},
	} {
		if got := kube.CertCovers(c.names, c.host); got != c.want {
			t.Errorf("CertCovers(%q, %q) = %v", c.names, c.host, got)
		}
	}
}
