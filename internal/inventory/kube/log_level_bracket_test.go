package kube

import "testing"

// nginx writes its level in lower case after the date.
func TestLowerCaseBracketLevelIsRead(t *testing.T) {
	lines := []string{
		"/docker-entrypoint.sh: Configuration complete; ready for start up",
		"2026/12/22 22:30:21 [notice] 1#1: start worker processes",
		"2026/12/22 22:30:21 [emerg] 1#1: unknown directive \"proxy\"",
	}
	if got := FirstErrorLine(lines); got != lines[2] {
		t.Errorf("first error line = %q", got)
	}
}
