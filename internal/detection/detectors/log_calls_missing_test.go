package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestAMissingServiceCountsWhenTheProgramsOwnSettingNamesIt(
	t *testing.T,
) {
	const lookup = "lookup adz on 10.96.0.10:53: no such host"
	const timeout = "timed out: UnableToConnect on adz:80/Interactive"
	for name, c := range map[string]struct {
		setting, exists, line, missing string
		want                           int
	}{
		"the setting names it": {"ADS=shop/adz:80", "ads",
			lookup, "adz.shop", 1},
		"no setting names it": {"ADS=shop/ads:80", "ads",
			lookup, "adz.shop", 0},
		"the Service came later": {"ADS=shop/adz:80", "adz",
			lookup, "adz.shop", 0},
		"the call timed out": {"ADS=shop/adz:80", "ads",
			timeout, "", 1},
	} {
		model, id := callsModel(2, "")
		put(model, id, t0, map[string]inventory.Value{
			kube.AttrReplicas:       inventory.Number(2),
			kube.AttrReadyReplicas:  inventory.Number(2),
			kube.AttrLogCallLine:    inventory.Text(c.line),
			kube.AttrLogCallMissing: inventory.Text(c.missing),
			kube.AttrLogCallSince:   inventory.Time(t0)})
		pod := newID(kube.KindPod, "shop", "web-1")
		put(model, pod, t0, map[string]inventory.Value{
			kube.AttrServiceSettings: inventory.Text(c.setting)})
		link(model, pod, inventory.OwnedBy, id)
		put(model, newID(kube.KindService, "shop", c.exists), t0, nil)
		got := evaluate(LogCallsFailing{}, model, t0.Add(time.Minute), id,
			nil)
		assert.Len(t, got.Findings, c.want, name)
		if c.want > 0 {
			assert.Equal(t, "its log keeps reporting calls to Service adz, "+
				"which does not exist", got.Findings[0].Summary)
		}
	}
}
