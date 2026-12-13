package compose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/rootcause"
)

func TestLikelyCauseNeverPairsWithHighConfidence(t *testing.T) {
	f := caseFacts{ok: true}
	if got := likelyCause(f, "Error: required environment variable "+
		"STRIPE_KEY is not set"); len(got) != 1 {
		t.Fatalf("no likely cause for a clear line: %v", got)
	}
	// An incident with a cause of its own says "Cause", never "Likely
	// cause": a cause that can be High is not read from a line.
	f.p.Cause = &rootcause.CauseRecord{}
	if got := likelyCause(f, "Error: required environment variable "+
		"STRIPE_KEY is not set"); len(got) != 0 {
		t.Fatalf("likely cause beside a cause: %v", got)
	}
}

func TestLikelyCauseStaysOffWhenTurnedOff(t *testing.T) {
	f := caseFacts{ok: true, noLogLines: true}
	if got := likelyCause(f, "Error: required environment variable "+
		"STRIPE_KEY is not set"); len(got) != 0 {
		t.Fatalf("likely cause while turned off: %v", got)
	}
}

// The accuracy numbers of the log reader are measurements on fixtures;
// no message or golden may state them.
func TestMessagesHoldNoLogReaderMeasurement(t *testing.T) {
	files, err := filepath.Glob("testdata/*")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		for _, bad := range []string{"97.9%", "79%"} {
			if strings.Contains(string(data), bad) {
				t.Errorf("%s holds %q", file, bad)
			}
		}
	}
	for _, bad := range []string{"97.9%", "79%"} {
		if strings.Contains(LikelyCausePrefix, bad) {
			t.Errorf("the prefix holds %q", bad)
		}
	}
}
