package incident

import "testing"

func TestServiceAtRiskIsTrafficLostOrServingDown(t *testing.T) {
	cases := map[string]Incident{
		"none":         {},
		"traffic lost": {trafficLost: true},
		"serving down": {servingDown: true},
	}
	want := map[string]bool{"none": false, "traffic lost": true,
		"serving down": true}
	for name, p := range cases {
		if got := p.ServiceAtRisk(); got != want[name] {
			t.Errorf("%s: ServiceAtRisk = %v, want %v", name, got,
				want[name])
		}
	}
}
