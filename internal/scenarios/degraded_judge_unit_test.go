package scenarios

import (
	"reflect"
	"testing"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// judgedWrong judges a cause stated on a root the label does not allow,
// with the cause the test shapes.
func judgedWrong(
	cause rootcause.CauseRecord, family string,
) []string {
	api := entityID("deployment", "shop", "api")
	e := expectation{Name: "x", Root: api.String(), Tier: "notify"}
	stated := entityID("node", "", "n1")
	cause.Root = stated
	p := incident.Incident{ID: "inc-1", Root: stated, Cause: &cause}
	return degradedWrongRoots(e, nil, []announcement{{
		at: judgeAt(1), incident: p}}, family)
}

func TestDegradedJudgeCountsAFindingOutsideTheLabel(t *testing.T) {
	t.Parallel()
	got := judgedWrong(rootcause.CauseRecord{Rule: "node-not-ready"}, "")
	if len(got) != 1 {
		t.Errorf("a confirmed cause outside the label: %v", got)
	}
}

func TestDegradedJudgeSparesSelfAndUnconfirmedHedge(t *testing.T) {
	t.Parallel()
	rival := &rootcause.CauseRecord{Rule: "rollout",
		Root: entityID("deployment", "shop", "b")}
	cases := map[string]rootcause.CauseRecord{
		"self":   {Rule: explain.RuleSelf},
		"hedge":  {Rival: rival},
		"hedged": {Rule: "", Rival: rival},
	}
	for name, c := range cases {
		if got := judgedWrong(c, ""); len(got) != 0 {
			t.Errorf("%s counted as wrong: %v", name, got)
		}
	}
	confirmed := rootcause.CauseRecord{Rule: "rollout", Rival: rival}
	if got := judgedWrong(confirmed, ""); len(got) == 0 {
		t.Error("a confirmed cause with a rival must still count")
	}
}

func TestDegradedJudgeAcceptsProximateRoots(t *testing.T) {
	t.Parallel()
	for _, kind := range []inventory.Kind{rootcause.KindScheduling,
		explain.KindFailureSignature, explain.KindFinalizer,
		"cluster-dns", "controller-manager"} {
		stated := inventory.EntityID{Kind: kind, Name: "x"}
		e := expectation{Name: "x", Root: "deployment/shop/api",
			Tier: "notify"}
		p := incident.Incident{ID: "inc-1", Root: stated,
			Cause: &rootcause.CauseRecord{Root: stated, Rule: "r"}}
		got := degradedWrongRoots(e, nil, []announcement{{
			at: judgeAt(1), incident: p}}, "")
		if len(got) != 0 {
			t.Errorf("%s root counted as wrong: %v", kind, got)
		}
	}
	for _, rule := range []string{"claim-not-usable",
		"helper-container-blocks-pod"} {
		if got := judgedWrong(rootcause.CauseRecord{Rule: rule},
			""); len(got) != 0 {
			t.Errorf("rule %s counted as wrong: %v", rule, got)
		}
	}
}

func TestDegradedJudgeAcceptsAHiddenKindNamedUnverified(t *testing.T) {
	t.Parallel()
	c := rootcause.CauseRecord{Rule: "node-not-ready",
		Unverified: []string{"services in shop"}}
	if got := judgedWrong(c, "forbidden-service"); len(got) != 0 {
		t.Errorf("a cause that names the hidden kind: %v", got)
	}
	if got := judgedWrong(c, "forbidden-endpointslice"); len(got) == 0 {
		t.Error("naming another kind must not excuse the cause")
	}
	if got := judgedWrong(c, "late-start"); len(got) == 0 {
		t.Error("only a forbidden family excuses by Unverified")
	}
}

// Events of one reason with different messages are different events
// the API lists: a relist keeps each, not just the last.
func TestRestoreRelistKeepsEventsOfOneReasonByMessage(t *testing.T) {
	t.Parallel()
	entries := []replay.Entry{
		noteAt(judgeAt(0), "BackOff", "first"),
		noteAt(judgeAt(1), "BackOff", "second"),
		noteAt(judgeAt(2), "BackOff", "second"),
	}
	got := messagesOf(restoreRelist(entries, judgeAt(3)))
	if !reflect.DeepEqual(got, []string{"first", "second"}) {
		t.Errorf("relist kept %v, want both messages once", got)
	}
}
