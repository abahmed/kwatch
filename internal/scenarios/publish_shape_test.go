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

// The stated-cause rate comes from the same counts as correct root, is
// rounded once and printed as that rounded value, and is published.
func TestStatedCauseRate(t *testing.T) {
	t.Parallel()
	cases := []scorecard.Case{
		{Expected: "deployment/ns/a", Actual: "deployment/ns/a",
			Correct: true, Confidence: 0.9, ExpectsRoot: true},
		{Expected: "node//n1", Actual: "node//n2", Confidence: 0.5,
			ExpectsRoot: true},
		{Expected: "deployment/ns/b", Actual: "deployment/ns/b",
			Correct: true, ExpectsRoot: true},
		{Expected: "unknown", Correct: true},
		{Expected: "pod/ns/c", Actual: "pod/ns/c", Correct: true,
			Confidence: 0.4, ExpectsRoot: true, Unconfirmed: true},
		{Expected: "node//n3", Actual: "node//n3", Correct: true,
			Confidence: 0.8, ExpectsRoot: true},
	}
	acc := scorecard.ScoreCases(cases)
	want := statedRate{Cases: 6, Stated: 3, Wrong: 1, Percent: 50}
	if got := statedCauseRate(acc); got != want {
		t.Errorf("rate %+v, want %+v", got, want)
	}
	if got := statedCauseRate(scorecard.ScoreCases(cases[:3])); got.
		Percent != 66.7 {
		t.Errorf("2 of 3 rounds to %v, want 66.7", got.Percent)
	}
	line := statedRateLine(scorecard.ScoreCases(cases[:3]))
	if !strings.Contains(line, "in 2 of 3 labelled cases (66.7%); "+
		"1 wrong.") {
		t.Errorf("line %q", line)
	}
	data, err := json.Marshal(buildAccuracy(publishMeta{}, cases,
		cases, 1, 1))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"statedCauseRate":{"cases":6,`+
		`"stated":3,"wrong":1,"percent":50}`) {
		t.Errorf("accuracy.json lacks statedCauseRate: %s", data)
	}
}
