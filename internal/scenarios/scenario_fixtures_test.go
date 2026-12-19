package scenarios

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/abahmed/kwatch/internal/replay"
)

// Directories of the committed logs. The labelled set may be used to
// develop the engine; the held-out set never is (see heldout_test.go).
var (
	labelledDir = "testdata"
	heldoutDir  = filepath.Join("testdata", "heldout")
)

func logPath(dir, name string) string {
	return filepath.Join(dir, name+".jsonl")
}

func expectPath(dir, name string) string {
	return filepath.Join(dir, name+".expect.json")
}

// encodeLog and encodeExpectation render the committed files.
func encodeLog(t *testing.T, log replay.Log) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := replay.Write(&buf, log); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encodeExpectation(t *testing.T, e expectation) []byte {
	t.Helper()
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(data, '\n')
}

// TestScenarioFixtures keeps the committed logs and labels in step with
// their generators. Regenerate them with:
//
//	go test ./internal/scenarios -run 'TestScenarioFixtures/name$' -update
//
// -update must name the scenarios it rewrites; see guards_test.go.
func TestScenarioFixtures(t *testing.T) {
	requireScopedUpdate(t)
	runParallelUnlessUpdating(t)
	seen := map[string]bool{}
	checkFixtures(t, labelledDir, library(), seen)
	checkFixtures(t, heldoutDir, heldoutLibrary(), seen)
}

// checkFixtures compares, or with -update rewrites, the committed files
// of scenarios in dir. seen catches a name used twice in either set.
func checkFixtures(
	t *testing.T, dir string, scenarios []scenario, seen map[string]bool,
) {
	t.Helper()
	for _, s := range scenarios {
		name := s.expect.Name
		if seen[name] {
			t.Fatalf("scenario %s is defined twice", name)
		}
		seen[name] = true
		t.Run(name, func(t *testing.T) {
			checkFixture(t, dir, s)
		})
	}
}

func checkFixture(t *testing.T, dir string, s scenario) {
	t.Helper()
	name := s.expect.Name
	files := map[string][]byte{
		logPath(dir, name): encodeLog(t,
			s.generate(scenarioStart, "")),
		expectPath(dir, name): encodeExpectation(t, s.expect),
	}
	for path, want := range files {
		if *update {
			if err := os.WriteFile(path, want, 0o600); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s is stale; rerun with -update", path)
		}
	}
}

// TestScenarioLabelsAreComplete checks every label can be judged.
func TestScenarioLabelsAreComplete(t *testing.T) {
	for _, s := range append(library(), heldoutLibrary()...) {
		e := s.expect
		switch {
		case e.Name == "" || e.Description == "":
			t.Errorf("%+v needs a name and a description", e)
		case e.Quiet && (e.Root != "" || e.MaxMessages != 0):
			t.Errorf("%s: a quiet scenario has no root and no messages",
				e.Name)
		case !e.Quiet && (e.Root == "" || e.MaxMessages <= 0 ||
			e.Tier == ""):
			t.Errorf("%s needs a root, a tier and a message budget", e.Name)
		}
	}
}

// loadScenario reads a committed labelled log and its label.
func loadScenario(t *testing.T, name string) (replay.Log, expectation) {
	t.Helper()
	return loadScenarioFrom(t, labelledDir, name)
}

// loadScenarioFrom reads a committed log and its label from dir.
func loadScenarioFrom(
	t *testing.T, dir, name string,
) (replay.Log, expectation) {
	t.Helper()
	log, e, err := readScenarioFrom(dir, name)
	if err != nil {
		t.Fatal(err)
	}
	return log, e
}

// readScenarioFrom is loadScenarioFrom for callers that cannot fail a test.
func readScenarioFrom(dir, name string) (replay.Log, expectation, error) {
	var e expectation
	file, err := os.Open(logPath(dir, name))
	if err != nil {
		return replay.Log{}, e, err
	}
	defer func() { _ = file.Close() }()
	log, err := replay.Read(file)
	if err != nil {
		return replay.Log{}, e, fmt.Errorf("%s: %w", name, err)
	}
	data, err := os.ReadFile(expectPath(dir, name))
	if err != nil {
		return replay.Log{}, e, err
	}
	if err := json.Unmarshal(data, &e); err != nil {
		return replay.Log{}, e, fmt.Errorf("%s: %w",
			expectPath(dir, name), err)
	}
	return log, e, nil
}
