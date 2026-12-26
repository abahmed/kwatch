package compose

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

const ownFlagLine = "invoicer: error: unknown flag --port"

func ownCauseFacts(mode string) caseFacts {
	var f caseFacts
	f.ok = true
	f.p.Root = inventory.CoreID(kube.KindDeployment, "billing", "invoicer")
	f.p.Cause = &rootcause.CauseRecord{
		Root: f.p.Root, Rule: explain.OwnLogRow,
		Mode: detection.Mode(mode), SharedError: ownFlagLine,
	}
	return f
}

func TestOwnLogCauseIsLikelyAndQuotesTheLine(t *testing.T) {
	for mode, want := range map[string]string{
		string(explain.ModeOwnInvalidSetting): "invalid configuration",
		string(explain.ModeOwnPortInUse):      "a port already in use",
		string(explain.ModeOwnSchema): "a database schema the code " +
			"does not match",
	} {
		got := ownLogSentences(ownCauseFacts(mode), "")
		if len(got) != 1 || got[0].part != partCause {
			t.Fatalf("%s: sentences = %+v", mode, got)
		}
		text := got[0].text
		if !strings.HasPrefix(text, LikelyCausePrefix+want+" (log: ") ||
			!strings.Contains(text, ownFlagLine) {
			t.Errorf("%s: text = %q", mode, text)
		}
	}
}

func TestOwnLogSentenceStaysOffWithoutLogLines(t *testing.T) {
	f := ownCauseFacts(string(explain.ModeOwnInvalidSetting))
	f.noLogLines = true
	if got := ownLogSentences(f, ""); len(got) != 0 {
		t.Fatalf("sentences with log lines off: %+v", got)
	}
}

func TestOwnLogSentenceNeedsAKnownClass(t *testing.T) {
	if got := ownLogSentences(ownCauseFacts("Own.Setup"), ""); got != nil {
		t.Fatalf("sentences for an unknown class: %+v", got)
	}
}

// likelyCause routes an own-log cause to its own sentence, which an
// incident with another cause never gets.
func TestLikelyCauseTellsAnOwnLogCause(t *testing.T) {
	f := ownCauseFacts(string(explain.ModeOwnInvalidSetting))
	got := likelyCause(f, "something else")
	if len(got) != 1 || !strings.Contains(got[0].text, ownFlagLine) {
		t.Fatalf("sentences = %+v", got)
	}
}

// The cause sentence quotes the line, so the "It fails with" sentence
// and the "Every error mentions it" proof are not said again.
func TestOwnLogMessageSaysTheLineOnce(t *testing.T) {
	f := ownCauseFacts(string(explain.ModeOwnInvalidSetting))
	f.lead.Evidence = []detection.Evidence{{Label: "error",
		Value: ownFlagLine}}
	got := errorSentences(f)
	if len(got) != 1 || got[0].part != partCause {
		t.Fatalf("sentences = %+v", got)
	}
	item := rootcause.Proof{Code: rootcause.ProofErrorsName, Supports: true}
	if !skipProof(f, item, "Every error mentions it.") {
		t.Fatal("the errors-name proof was kept")
	}
}

func TestOwnLogLeadIsThePlainState(t *testing.T) {
	f := ownCauseFacts(string(explain.ModeOwnInvalidSetting))
	f.lead = detection.Finding{Entity: f.p.Root,
		Mode: detection.ModeCrashLoop}
	t.Logf("lead = %q", leadText(f))
	if got, want := leadText(f), ownLead(f); got != want {
		t.Fatalf("lead = %q, want the plain state %q", got, want)
	}
}

func TestOwnLogCauseOnlyForItsRow(t *testing.T) {
	if ownLogCause(nil) || ownLogCause(&rootcause.CauseRecord{
		Rule: "rollout"}) {
		t.Fatal("another cause was read as an own-log cause")
	}
}

// An update that says the problem is back quotes the line, inside the
// cause it was read as.
func TestOwnLogUpdateKeepsTheLine(t *testing.T) {
	f := ownCauseFacts(string(explain.ModeOwnInvalidSetting))
	f.lead.Evidence = []detection.Evidence{{Label: "error",
		Value: ownFlagLine}}
	got := strongestProof(f)
	if len(got) != 1 || !strings.Contains(got[0].text, ownFlagLine) {
		t.Fatalf("sentences = %+v", got)
	}
}

func TestOwnLogTellsTheKubeletAnswerAsAnError(t *testing.T) {
	got := ownLogSentences(
		ownCauseFacts(string(explain.ModeOwnRootImage)), "")
	if len(got) != 1 || !strings.Contains(got[0].text, " (error: ") {
		t.Fatalf("sentences = %+v", got)
	}
}

// Between two pulls the kubelet only says that it waits; the message
// still says why the image cannot be pulled.
func TestOwnLogCauseSurvivesTheBackOffNote(t *testing.T) {
	f := ownCauseFacts(string(explain.ModeOwnImagePlatform))
	f.p.Cause.SharedError = ""
	f.lead = detection.Finding{Evidence: []detection.Evidence{{
		Label: detection.EvidenceError,
		Value: `Back-off pulling image "r.example/api:9"`,
	}}}
	got := errorSentences(f)
	want := "Likely cause: an image that is not built for this node's CPU."
	if len(got) != 1 || got[0].text != want {
		t.Fatalf("sentences = %+v", got)
	}
}
