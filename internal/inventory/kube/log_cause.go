package kube

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/failtext"
)

// Libraries wrap the error they met in their own: a Java trace prints one
// "Caused by:" per layer, and Spring writes "nested exception is …" into
// the message. The outer layers say what was attempted; the line worth
// quoting is the one that says what went wrong.

const (
	causedBy = "Caused by: "
	nestedIn = "nested exception is "
)

// logHeader is what logging frameworks write before the message: date,
// level, process and thread, logger name.
var logHeader = regexp.MustCompile(`^\d{4}-\d\d-\d\d[ T][\d:.,]+\S*\s+` +
	`(?:TRACE|DEBUG|INFO|WARN|ERROR|FATAL)\s+(?:\d+\s+)?---\s+` +
	`(?:\[[^\]]*\]\s+)+\S+\s*: `)

// exceptionLine is an exception's own first line: its class, then its
// message. A logger prints it under the message it was logged with.
var exceptionLine = regexp.MustCompile(
	`^(?:[a-z_][\w$]*\.)+[A-Z][\w$]*(?:Exception|Error)(?:: |$)`)

// namesFault are the words of an error that is no wrapper.
var namesFault = regexp.MustCompile(failtext.Unmet + `|` +
	failtext.Denied + `|` + failtext.PortTaken)

// causeIn is what went wrong in the error that starts at lines[i]: the
// layer of its trace that names a known fault, else the innermost one.
// The trace of an error is the run of frames and "Caused by:" lines that
// follows it; under a logged message the exception itself comes first.
func causeIn(lines []string, i int) string {
	first := klogHeader.ReplaceAllString(strings.TrimSpace(lines[i]), "")
	logged := logHeader.MatchString(first)
	innermost := ""
	for _, line := range lines[i+1:] {
		line = strings.TrimSpace(line)
		cause, isCause := strings.CutPrefix(line, causedBy)
		if !isCause && innermost == "" && logged &&
			exceptionLine.MatchString(line) {
			cause, isCause = line, true
		}
		if !isCause {
			if line != "" && !stackFrame.MatchString(line) {
				break
			}
			continue
		}
		innermost = cause
		if namesFault.MatchString(strings.ToLower(cause)) {
			break
		}
	}
	if innermost == "" {
		innermost = logHeader.ReplaceAllString(first, "")
	}
	if at := strings.LastIndex(innermost, nestedIn); at >= 0 {
		innermost = innermost[at+len(nestedIn):]
	}
	if strings.TrimSpace(innermost) == "" {
		return first
	}
	return announced(innermost, lines[i+1:])
}

// announced is the line after one that only announces it ("Java Network
// Exception:"), or the line itself.
func announced(line string, next []string) string {
	if !strings.HasSuffix(strings.TrimSpace(line), ":") {
		return line
	}
	for _, l := range next {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if stackFrame.MatchString(l) || strings.HasSuffix(l, ":") {
			break
		}
		return l
	}
	return line
}
