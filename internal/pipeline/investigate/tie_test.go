package investigate

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

var (
	tieFlags = inventory.CoreID(kube.KindConfigMap, "shop", "flags")
	tieKeys  = inventory.CoreID(kube.KindSecret, "shop", "keys")
	tieApp   = kube.ContainerID("shop", "web-1", "app")
)

// settled runs settleTie between two causes for a crash of tieApp and
// returns the cause blamed, if any.
func settled(
	t *testing.T, log []string, observations ...inventory.Observation,
) []inventory.EntityID {
	t.Helper()
	pod := inventory.CoreID(kube.KindPod, "shop", "web-1")
	model := testModel(t, append(observations,
		observed(pod, nil), related(tieApp, inventory.PartOf, pod),
		observed(tieApp, map[string]inventory.Value{
			kube.AttrLastExitCode: inventory.Number(1),
			kube.AttrRestarts:     inventory.Number(3)}))...)
	var blamed []inventory.EntityID
	settleTie(context.Background(), Sources{Model: model,
		Now: func() time.Time { return investigatedAt.Add(time.Minute) },
		Logs: func(context.Context, inventory.EntityID) []string {
			return log
		},
		Evidence: func(_ context.Context, obs ...inventory.Observation) {
			for _, o := range obs {
				blamed = append(blamed, o.Entity)
			}
		}},
		incident.Incident{Root: pod, Cause: &rootcause.CauseRecord{
			Root: tieFlags, Rival: &rootcause.CauseRecord{Root: tieKeys}}})
	return blamed
}

func TestTieIsSettledByTheNameInTheLog(t *testing.T) {
	log := []string{"fatal: initialization failed",
		"  while parsing FLAG_NEW_TAX"}
	edits := []inventory.Observation{
		changedFields(tieFlags, "data.FLAG_NEW_TAX"),
		changedFields(tieKeys, "data.signing-key")}
	assert.Equal(t, []inventory.EntityID{tieFlags},
		settled(t, log, edits...))
	assert.Empty(t, settled(t, log[:1], edits...), "names neither")
	assert.Empty(t, settled(t, append(log, "signing-key loaded"),
		edits...), "names both")
}

func TestPlainWordsNameNothing(t *testing.T) {
	for path, want := range map[string]string{
		"data.DB_HOST": "DB_HOST", "data.app.yaml": "app.yaml",
		"containers[web-api].image": "image", "env[LOG_DIR]": "LOG_DIR",
		"spec.maxReplicas": "maxReplicas"} {
		assert.Equal(t, want, lastName(path))
	}
	model := testModel(t, changedFields(tieFlags, "data.config",
		"data.image"))
	assert.False(t, hasNamedChange(model, tieFlags))
}

func TestConnectionClearsAnEndpointOnlyAgainstThePathToIt(t *testing.T) {
	verdicts := func(rival inventory.EntityID, r kube.CloseCallResult) int {
		n := 0
		noteConnection(context.Background(), Sources{
			Now: func() time.Time { return investigatedAt },
			Evidence: func(_ context.Context, o ...inventory.Observation) {
				n += len(o)
			}}, incident.Incident{Cause: &rootcause.CauseRecord{
			Root: closeDB, Rival: &rootcause.CauseRecord{Root: rival}}},
			closeDB, r)
		return n
	}
	open := kube.CloseCallResult{Connected: true}
	assert.Equal(t, 1, verdicts(closeDNS, open))
	assert.Zero(t, verdicts(tieKeys, open))
	assert.Equal(t, 1, verdicts(tieKeys, kube.CloseCallResult{Refused: true}))
	assert.Zero(t, verdicts(closeDNS, kube.CloseCallResult{TimedOut: true}))
}
