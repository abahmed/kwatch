package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestReleaseNumbersShowOnlyWhatRoseClearly(t *testing.T) {
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	root := inventory.CoreID(kube.KindDeployment, "shop", "api")
	read := func(numbers map[string]float64) *ReleaseNumbers {
		model := inventory.NewModel(inventory.Options{})
		attrs := map[string]inventory.Value{}
		if numbers != nil {
			attrs[kube.AttrReleaseSince] = inventory.Time(at)
		}
		for name, n := range numbers {
			attrs[name] = inventory.Number(n)
		}
		_, err := model.Apply(inventory.Observation{
			Kind: inventory.Observed, Source: "test", At: at, Entity: root,
			Attributes: attrs})
		require.NoError(t, err)
		return ReleaseNumbersOf(model, Incident{Root: root})
	}
	const mi = 1 << 20
	assert.Nil(t, read(nil), "no release")
	assert.Nil(t, read(map[string]float64{
		kube.AttrReleaseMemoryBefore: 200 * mi,
		kube.AttrReleaseMemoryAfter:  210 * mi,
		kube.AttrReleaseErrorsBefore: 3,
		kube.AttrReleaseErrorsAfter:  2,
	}), "nothing rose")
	assert.Nil(t, read(map[string]float64{
		kube.AttrReleaseMemoryAfter: 900 * mi}), "nothing to compare with")

	got := read(map[string]float64{
		kube.AttrReleaseMemoryBefore: 200 * mi,
		kube.AttrReleaseMemoryAfter:  480 * mi,
		kube.AttrReleaseErrorsBefore: 0,
		kube.AttrReleaseErrorsAfter:  12,
	})
	require.NotNil(t, got)
	assert.Equal(t, &BeforeAfter{200 * mi, 480 * mi}, got.Memory)
	assert.Equal(t, &BeforeAfter{0, 12}, got.Errors)
	assert.Nil(t, got.Throttled)
	assert.Nil(t, ReleaseNumbersOf(nil, Incident{Root: root}))
}
