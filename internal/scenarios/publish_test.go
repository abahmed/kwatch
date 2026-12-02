package scenarios

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/scorecard"
)

// The published figures (PUBLISHING.md). TestPublishArtifacts writes
// accuracy.json and sample-alerts.json when KWATCH_PUBLISH_DIR is set;
// the release workflow attaches them to each stable release.
const (
	publishDirEnv = "KWATCH_PUBLISH_DIR"
	// sampleScenario is the fixed story the sample alerts render.
	sampleScenario = "oom-limit-too-low"
)

// publishMeta says which build the figures describe. The release
// workflow supplies it; nothing here reads the wall clock.
type publishMeta struct {
	Version     string `json:"version"`
	Commit      string `json:"commit"`
	GeneratedAt string `json:"generatedAt"`
}

// accuracySet is the score of one set of labelled scenarios.
type accuracySet struct {
	Scenarios       int            `json:"scenarios"`
	Cases           int            `json:"cases"`
	Correct         int            `json:"correct"`
	AccuracyPercent float64        `json:"accuracyPercent"`
	Categories      map[string]cat `json:"categories"`
	// StatedCauseRate is a later, optional field: files published
	// before it lack it.
	StatedCauseRate statedRate `json:"statedCauseRate"`
}

type cat struct {
	Cases   int `json:"cases"`
	Correct int `json:"correct"`
}

// accuracyDoc is accuracy.json. The top-level figures are the labelled
// set; the held-out set is scored on its own, never tuned against.
type accuracyDoc struct {
	publishMeta
	accuracySet
	WrongHigh int         `json:"wrongHighConfidence"`
	HeldOut   accuracySet `json:"heldOut"`
	Method    string      `json:"method"`
}

const accuracyMethod = "Each labelled scenario is a recorded cluster " +
	"story with the root cause a person who knows Kubernetes would " +
	"name. kwatch replays it and a case is correct when the first " +
	"incident people hear about ends rooted at the expected entity, " +
	"or states no cause when the label expects none. Scenarios are " +
	"labelled before their first replay. accuracyPercent is " +
	"correct / cases, rounded to one decimal; categories group cases " +
	"by the kind of the expected root. statedCauseRate counts the " +
	"cases whose message names a specific cause (stated), how many " +
	"of those are wrong, and stated / cases as percent, rounded to " +
	"one decimal; a right fallback to the failing entity or a right " +
	"\"no cause\" answer is correct but not stated. The held-out " +
	"set is scored separately and never used to tune the engine."

func roundOne(v float64) float64 { return math.Round(v*10) / 10 }

func scoreSet(scenarios int, cases []scorecard.Case) accuracySet {
	acc := scorecard.ScoreCases(cases)
	set := accuracySet{
		Scenarios: scenarios, Cases: acc.Cases, Correct: acc.Correct,
		AccuracyPercent: roundOne(acc.CorrectPercent()),
		Categories:      map[string]cat{},
		StatedCauseRate: statedCauseRate(acc),
	}
	for _, c := range cases {
		kind, _, _ := strings.Cut(c.Expected, "/")
		entry := set.Categories[kind]
		entry.Cases++
		if c.Correct {
			entry.Correct++
		}
		set.Categories[kind] = entry
	}
	return set
}

func buildAccuracy(
	meta publishMeta, labelled, heldout []scorecard.Case,
	labelledScenarios, heldoutScenarios int,
) accuracyDoc {
	return accuracyDoc{
		publishMeta: meta,
		accuracySet: scoreSet(labelledScenarios, labelled),
		WrongHigh:   scorecard.ScoreCases(labelled).WrongHigh,
		HeldOut:     scoreSet(heldoutScenarios, heldout),
		Method:      accuracyMethod,
	}
}

// sampleAlert is one rendered first alert of the sample scenario.
type sampleAlert struct {
	Edition  string       `json:"edition"`
	Scenario string       `json:"scenario"`
	Text     string       `json:"text"`
	Fields   sampleFields `json:"fields"`
}

type sampleFields struct {
	Marker     string       `json:"marker"`
	Status     string       `json:"status"`
	Short      string       `json:"short"`
	Note       string       `json:"note"`
	Proof      string       `json:"proof,omitempty"`
	Confidence string       `json:"confidence,omitempty"`
	Steps      []sampleStep `json:"steps,omitempty"`
}

type sampleStep struct {
	Text    string `json:"text,omitempty"`
	Command string `json:"command,omitempty"`
}

type sampleDoc struct {
	publishMeta
	Alerts []sampleAlert `json:"alerts"`
}

func sampleOf(edition string, m notification.Message) sampleAlert {
	f := sampleFields{
		Marker: m.Marker, Status: m.Status.String(), Short: m.Short,
		Note: m.Note, Confidence: m.Confidence,
	}
	for _, s := range m.Steps {
		f.Steps = append(f.Steps,
			sampleStep{Text: s.Text, Command: s.Command})
	}
	return sampleAlert{Edition: edition, Scenario: sampleScenario,
		Text: m.Plain(), Fields: f}
}

func firstMessage0(t testing.TB, r replay.Result) notification.Message {
	t.Helper()
	if len(r.Messages) == 0 {
		t.Fatalf("scenario %s sent no message", sampleScenario)
	}
	return r.Messages[0]
}

func buildSamples(t *testing.T, meta publishMeta) sampleDoc {
	t.Helper()
	_, _, pro := replayScenario(t, labelledDir, sampleScenario)
	community := replayCommunity(t, sampleScenario)
	return sampleDoc{publishMeta: meta, Alerts: []sampleAlert{
		sampleOf("community", firstMessage0(t, community)),
		sampleOf("pro", firstMessage0(t, pro)),
	}}
}

func writeJSON(t *testing.T, dir, name string, v any) {
	t.Helper()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestPublishArtifacts writes the published files into
// $KWATCH_PUBLISH_DIR, from KWATCH_VERSION, KWATCH_COMMIT and
// KWATCH_GENERATED_AT:
//
//	KWATCH_PUBLISH_DIR=_output go test ./internal/scenarios \
//	  -run TestPublishArtifacts -count=1
func TestPublishArtifacts(t *testing.T) {
	dir := os.Getenv(publishDirEnv)
	if dir == "" {
		t.Skipf("set %s to write accuracy.json and sample-alerts.json",
			publishDirEnv)
	}
	meta := publishMeta{
		Version:     envOr("KWATCH_VERSION", "dev"),
		Commit:      envOr("KWATCH_COMMIT", "unknown"),
		GeneratedAt: envOr("KWATCH_GENERATED_AT", ""),
	}
	labelled := measureLabelled(t)
	heldout := measureHeldOut(t)
	writeJSON(t, dir, "accuracy.json", buildAccuracy(meta,
		labelled.cases, heldout.cases,
		len(labelled.verdicts), len(heldout.verdicts)))
	writeJSON(t, dir, "sample-alerts.json", buildSamples(t, meta))
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func sortedKeys(m map[string]cat) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
