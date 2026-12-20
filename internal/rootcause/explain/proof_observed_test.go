package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// A cause with no finding, change or proof of its own still records
// what kwatch saw of its root.
func TestRecordKeepsTheMatchedModeAsProof(t *testing.T) {
	root := inventory.CoreID(kube.KindService, "shop", "gone")
	got := Snapshot{}.Record(Cause{Row: "routed-missing", Root: root,
		Mode: ModeMissing, Confidence: 0.75})
	if len(got.Proof) != 1 ||
		got.Proof[0].Code != rootcause.ProofRootObserved ||
		got.Proof[0].Fields[0] != string(ModeMissing) ||
		!got.Proof[0].Supports {
		t.Fatalf("proof = %+v", got.Proof)
	}
}

// A workload blamed for itself has no mode: its own symptom is what
// was seen.
func TestRecordKeepsTheSymptomOfASelfCause(t *testing.T) {
	root := inventory.CoreID(kube.KindService, "shop", "service-a")
	s := Snapshot{Findings: map[inventory.EntityID][]detection.Finding{
		root: {{Entity: root, Reason: "ServiceNoEndpoints",
			Health: detection.Failing, Symptom: true}}}}
	got := s.Record(Cause{Row: "self", Root: root, Confidence: 0.5})
	if len(got.Proof) != 1 || got.Proof[0].Fields[0] != "ServiceNoEndpoints" {
		t.Fatalf("proof = %+v", got.Proof)
	}
}

// Proof a scorer gave, or a finding of the root, is not doubled.
func TestRecordAddsNoObservedProofBesideOthers(t *testing.T) {
	root := inventory.CoreID(kube.KindNode, "", "n1")
	s := Snapshot{Findings: map[inventory.EntityID][]detection.Finding{
		root: {{Entity: root, Reason: "NodeNotReady",
			Health: detection.Failing}}}}
	got := s.Record(Cause{Row: "r", Root: root, Mode: "NotReady"})
	if len(got.Proof) != 0 || len(got.RootFindings) != 1 {
		t.Fatalf("record = %+v", got)
	}
	got = Snapshot{}.Record(Cause{Row: "r", Root: root, Mode: "Missing",
		Contributions: []Contribution{{Code: rootcause.ProofCreated,
			Weight: 0.1}}})
	if len(got.Proof) != 1 || got.Proof[0].Code != rootcause.ProofCreated {
		t.Fatalf("proof = %+v", got.Proof)
	}
}
