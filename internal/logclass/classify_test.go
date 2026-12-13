package logclass

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

func TestClassifyOddLinesStayUnknown(t *testing.T) {
	odd := []string{"", "   ", "=====", strings.Repeat("x", 5000),
		strings.Repeat("connection ", 800),
		"\u9519\u8bef: \u65e0\u6cd5\u8fde\u63a5 db:5432",
		"Fehler: Verbindung zum Server abgelehnt",
		"\u062e\u0637\u0623 \u0641\u064a \u0627\u0644\u0627\u062a",
		"\x00\x01\x02", "{}", `{"level":"error"}`, "level=error",
		"null", "0000", "Done.",
		"at com.acme.Orders.load(Orders.java:42)",
		"Traceback (most recent call last):", "+ set -x",
		`{"level":"info","msg":"connection refused retry"}`}
	for _, line := range odd {
		if c, _, ok := Classify(line); ok {
			t.Errorf("%q got class %s, want none", short(line), c)
		}
	}
}

func TestClassifyNamesAClearCause(t *testing.T) {
	c, p, ok := Classify(
		`FATAL: password authentication failed for user "app"`)
	if !ok || c != RejectedCredentials {
		t.Fatalf("got %s %.2f %v, want rejected-credentials", c, p, ok)
	}
}

func TestParseRefusesACorruptModel(t *testing.T) {
	bad := append([]byte(nil), modelBytes...)
	bad[100] ^= 1
	if _, err := Parse(bad); err == nil {
		t.Error("a flipped byte parsed")
	}
	if _, err := Parse(modelBytes[:50]); err == nil {
		t.Error("a truncated model parsed")
	}
}

// TestModelFileMatchesItsRecordedSum fails when model.bin changes
// without model.bin.sha256, so a retrain is always a visible diff.
func TestModelFileMatchesItsRecordedSum(t *testing.T) {
	want, err := os.ReadFile("model.bin.sha256")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(modelBytes)
	if got := hex.EncodeToString(sum[:]); !strings.HasPrefix(
		string(want), got) {
		t.Errorf("model.bin sha256 %s, recorded %s", got, want)
	}
}

func BenchmarkClassifyLine(b *testing.B) {
	line := `ERROR: relation "orders" does not exist at character 15`
	Classify(line)
	b.ReportAllocs()
	for b.Loop() {
		Classify(line)
	}
}
