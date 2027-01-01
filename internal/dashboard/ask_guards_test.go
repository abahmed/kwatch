package dashboard

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestAskTellsWhatHoldsAWorkloadBack(t *testing.T) {
	tm := askModel(t)
	web := inventory.CoreID(kube.KindDeployment, "shop", "web")
	scaler := inventory.CoreID(kube.KindHPA, "shop", "web")
	policy := inventory.CoreID(kube.KindNetworkPolicy, "shop", "closed")
	active := kube.ConditionKey("ScalingActive")
	tm.observe(scaler, map[string]inventory.Value{
		kube.AttrMinReplicas:               inventory.Number(2),
		kube.AttrMaxReplicas:               inventory.Number(4),
		kube.AttrCurrentReplicas:           inventory.Number(4),
		active:                             inventory.Text("False"),
		active + kube.AttrConditionMessage: inventory.Text("no metrics")})
	tm.relate(scaler, inventory.Scales, web)
	tm.observe(policy, map[string]inventory.Value{
		kube.AttrSelector:    inventory.Text("app=web"),
		kube.AttrPolicyRules: inventory.Text(`{"i":true}`)})
	for _, c := range []struct{ kind, q, want string }{
		{"state", "is the autoscaler for web hitting max",
			"keeps 2 to 4 replicas, 4 now (its maximum); it can't scale: " +
				"no metrics"},
		{"problems", "why is the hpa not scaling web", "4 now (its maximum)"},
		{"problems", "is there a network policy blocking web",
			"network policy closed (allows no incoming traffic)"},
	} {
		s := askServer(t, sure(c.kind))
		s.SetModel(tm.m)
		wantAnswer(t, askQuestion(t, s, c.q), c.want)
	}
}
