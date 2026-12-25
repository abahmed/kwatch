package kube

import (
	"encoding/json"
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
)

// The share is that of the time nothing ran ("full") over five minutes,
// and a healthy container's few percent are not kept.
func TestStalledShareIsTheFullOneOfFiveMinutes(t *testing.T) {
	for full, want := range map[string]float64{"71.6": 72, "3.2": 0} {
		var psi psiStats
		if err := json.Unmarshal([]byte(`{"some":{"avg60":99,`+
			`"avg300":99},"full":{"avg60":99,"avg300":`+full+`}}`),
			&psi); err != nil {
			t.Fatal(err)
		}
		attrs := map[string]inventory.Value{}
		setStalled(attrs, AttrMemoryStalledPct, &psi)
		value, kept := attrs[AttrMemoryStalledPct]
		got, _ := value.AsNumber()
		if kept != (want > 0) || got != want {
			t.Errorf("full %s: kept %v as %v, want %v", full, kept, got,
				want)
		}
	}
}
