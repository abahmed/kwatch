package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestThePortTakenIsReadBehindTheBanner(t *testing.T) {
	lines := []string{
		"Error starting ApplicationContext. To display the conditions " +
			"report re-run your application with 'debug' enabled.",
		"2026-03-17 02:34:25.416 ERROR 1 --- [           main] " +
			"o.s.b.d.LoggingFailureAnalysisReporter   :",
		"", "APPLICATION FAILED TO START",
		"Web server failed to start. Port 15680 was already in use.", "",
	}
	assert.Equal(t, 4, firstTroubleIndex(lines))
	assert.Equal(t, 3, firstTroubleIndex(lines[1:]))
}

func TestAnErrorThatSaysWhyKeepsItsPlace(t *testing.T) {
	lines := []string{
		"2026-03-17 02:34:25.416 ERROR 1 --- [main] a.B : invalid setting X",
		"Port 15680 was already in use.",
	}
	assert.Equal(t, 0, firstTroubleIndex(lines))
	assert.Equal(t, 0, firstTroubleIndex([]string{"Error: no such table",
		"2026-03-17 02:34:25.416 WARN 1 --- [main] a.B : Port 9 was " +
			"already in use, trying 10"}))
}

// Spring Boot first warns that it gives up, in words that name a start
// that failed; the port is still what was wrong.
func TestThePortTakenIsReadBehindTheWarning(t *testing.T) {
	assert.Equal(t, 2, firstTroubleIndex([]string{
		"2026-03-17 02:34:25.120  WARN 1 --- [main] a.B : Exception " +
			"encountered during context initialization: Failed to start " +
			"bean 'webServerStartStop'; connection refused",
		"Error starting ApplicationContext.",
		"Web server failed to start. Port 15680 was already in use."}))
}
