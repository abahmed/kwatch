package kube

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A key in a format no pattern knows: only entropy detection catches it.
const entropyOnlySecret = "a8Xk29sLpQ0zVn47RtYh1BcDe3FgHj56"

func TestEntropyReachesEveryEvidenceHelper(t *testing.T) {
	text := "unable to authenticate " + entropyOnlySecret + " failed"
	for name, got := range map[string]string{
		"evidenceText": evidenceText(text),
		"eventText":    eventText(text),
		"boundedLabel": boundedLabel(text, 200),
		"logLines":     strings.Join(logLines([]byte(text+"\n")), "\n"),
	} {
		assert.NotContains(t, got, entropyOnlySecret, name)
		assert.Contains(t, got, "[redacted]", name)
	}
}

func TestLogLinesRedactsWholeLineBase64InPlace(t *testing.T) {
	body := "before\n" + strings.Repeat("AAAAAAAA", 8) + "\nafter\n"

	lines := logLines([]byte(body))

	assert.Equal(t, []string{"before", "[redacted]", "after"}, lines)
}
