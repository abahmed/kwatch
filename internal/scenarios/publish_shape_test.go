package scenarios

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/scorecard"
)

func TestAccuracyDocShape(t *testing.T) {
	t.Parallel()
	cases := []scorecard.Case{
		{Name: "a", Expected: "deployment/ns/a", Actual: "deployment/ns/a",
			Correct: true, Confidence: 0.9, ExpectsRoot: true},
		{Name: "b", Expected: "node//n1", Actual: "node//n2",
			Confidence: 0.5, ExpectsRoot: true},
		{Name: "c", Expected: "unknown", Actual: "", Correct: true},
	}
	meta := publishMeta{Version: "v1.2.3", Commit: "abc",
		GeneratedAt: "2026-01-02T03:04:05Z"}
	doc := buildAccuracy(meta, cases, cases[:1], 3, 1)
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"version", "commit", "generatedAt",
		"scenarios", "cases", "correct", "accuracyPercent",
		"categories", "heldOut", "method", "wrongHighConfidence"} {
		if _, ok := got[key]; !ok {
			t.Errorf("accuracy.json lacks %q", key)
		}
	}
	if doc.Correct != 2 || doc.AccuracyPercent != 66.7 {
		t.Errorf("correct %d, percent %v; want 2, 66.7",
			doc.Correct, doc.AccuracyPercent)
	}
	if got := sortedKeys(doc.Categories); strings.Join(got, ",") !=
		"deployment,node,unknown" {
		t.Errorf("categories %v", got)
	}
	if doc.HeldOut.AccuracyPercent != 100 {
		t.Errorf("held-out percent %v", doc.HeldOut.AccuracyPercent)
	}
}

func TestSampleAlertsShape(t *testing.T) {
	t.Parallel()
	doc := buildSamples(t, publishMeta{Version: "dev"})
	if len(doc.Alerts) != 2 ||
		doc.Alerts[0].Edition != "community" ||
		doc.Alerts[1].Edition != "pro" {
		t.Fatalf("want community then pro alerts, got %+v", doc.Alerts)
	}
	for _, a := range doc.Alerts {
		if a.Text == "" || a.Fields.Note == "" || a.Fields.Short == "" {
			t.Errorf("%s alert is empty: %+v", a.Edition, a)
		}
	}
	if strings.Contains(doc.Alerts[0].Text, "Fix:") {
		t.Error("community sample shows a Pro-only fix")
	}
	if !strings.Contains(doc.Alerts[1].Text, "Fix:") {
		t.Error("pro sample lacks its fix")
	}
}
