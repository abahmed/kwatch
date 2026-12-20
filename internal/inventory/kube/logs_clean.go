package kube

import "strings"

// CleanLogLines makes lines read elsewhere (a log backend) fit the
// container log rules: redacted as one body, blank and runtime-failure
// lines dropped, each line cut to the line cap, and at most the last
// logTailLines kept.
func CleanLogLines(lines []string) []string {
	out := logLines([]byte(strings.Join(lines, "\n")))
	if len(out) > logTailLines {
		out = out[len(out)-logTailLines:]
	}
	return out
}
