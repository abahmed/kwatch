package investigate

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Exit code 137 is said as the kill it is, with the limit it ran under.
func TestKilledWords(t *testing.T) {
	limited := inventory.Entity{Attributes: map[string]inventory.Attribute{
		kube.AttrMemoryLimit: {Value: inventory.Number(16 << 20)}}}
	for _, tc := range []struct {
		entity     inventory.Entity
		code, want string
	}{
		{limited, "1", ""},
		{inventory.Entity{}, "137", " (killed)"},
		{limited, "137", " (killed) under a memory limit of 16Mi"},
	} {
		if got := killedWords(tc.entity, tc.code); got != tc.want {
			t.Errorf("code %s: %q, want %q", tc.code, got, tc.want)
		}
	}
}
