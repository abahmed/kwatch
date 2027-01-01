package compose

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// youngPodMember is a failing container of pod, on a young node when
// young is set ("n3 1").
func youngPodMember(pod, young string) detection.Finding {
	f := detection.Finding{Entity: inventory.CoreID(kube.KindContainer,
		"shop", pod+"/app")}
	if young != "" {
		f.Evidence = []detection.Evidence{{
			Label: detection.EvidenceYoungNode, Value: young}}
	}
	return f
}

// Replicas on an old node fail too: the node's age is said of some of
// the failing pods, not of every one.
func TestYoungNodeSentencesSaySomeWhenOthersFailToo(t *testing.T) {
	got := youngNodeSentences(caseFacts{members: []detection.Finding{
		youngPodMember("orders-1-a", ""), youngPodMember("orders-1-b", "n3 1"),
		youngPodMember("search-1-a", ""), youngPodMember("search-1-b", "n3 2"),
		{Entity: inventory.CoreID(kube.KindDeployment, "shop", "orders"),
			Evidence: []detection.Evidence{{
				Label: detection.EvidenceYoungNode, Value: "n3 1"}}},
	}})
	want := "Some of the failing pods run on node n3, which joined " +
		"1 minute before they began failing."
	if len(got) != 1 || got[0].text != want {
		t.Fatalf("got %+v", got)
	}

	one := youngNodeSentences(caseFacts{members: []detection.Finding{
		youngPodMember("orders-1-a", ""), youngPodMember("orders-1-b", "n3 0"),
	}})
	want = "Some of the failing pods run on node n3, which joined " +
		"under a minute before they began failing."
	if len(one) != 1 || one[0].text != want {
		t.Fatalf("got %+v", one)
	}

	all := youngNodeSentences(caseFacts{members: []detection.Finding{
		youngPodMember("orders-1-b", "n3 1"),
		{Entity: inventory.CoreID(kube.KindPod, "shop", "orders-1-b"),
			Evidence: []detection.Evidence{{
				Label: detection.EvidenceYoungNode, Value: "n3 1"}}},
	}})
	want = "The failing pods run on node n3, which joined 1 minute " +
		"before they began failing."
	if len(all) != 1 || all[0].text != want {
		t.Fatalf("got %+v", all)
	}
}
