package kube

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/failtext"
)

// sourcePosition is a line that is only a source position, as a frame
// prints it. It is the whole line: a structured logger's "caller" field
// ("store/db.go:88") sits inside a line that says more.
const sourcePosition = `\S+\.(?:go|py|js|ts|java|rb|rs):\d+(?::\d+)?` +
	`(?: \+0x[0-9a-f]+)?$`

// stackFrame matches lines that only say where an error happened: Java
// and JavaScript "at" frames, Python "File" lines, Go goroutine headers
// and source positions, and elided-frame markers.
var stackFrame = regexp.MustCompile(`^(at \S+|File ".*", line \d+|` +
	`goroutine \d+ \[|` + sourcePosition + `|` +
	`\.\.\. \d+ more|Traceback \(most recent call last\)|#\d+ |` +
	`--- End of .*stack trace)`)

// frameLine is stackFrame for lines read from a running program's log:
// it takes "at" only in the shape a frame has.
var frameLine = regexp.MustCompile(`^(` +
	`at (?:async |new )?[^\s(]*[.<$][^\s(]* ?\(` +
	`|at .*:\d+(?::\d+)?\)?$` +
	`|File ".*", line \d+` +
	`|goroutine \d+ \[` +
	`|` + sourcePosition +
	`|\.\.\. \d+ more` +
	`|Traceback \(most recent call last\)` +
	`|--- End of .*stack trace)`)

// isFrameLine reports a line of a stack trace that names no error.
func isFrameLine(line string) bool {
	return frameLine.MatchString(strings.TrimSpace(line))
}

// exceptionHead is the line that names an exception, in any of the
// namespace styles: "Amazon.S3.AmazonS3Exception: Access Denied",
// "Unhandled exception. System.X: message".
var exceptionHead = regexp.MustCompile(
	`^(?:Unhandled exception\. |---> |Caused by: )?` +
		`(?:[\w$]+\.)+[\w$]*(?:Exception|Error)(?::|$)`)

// FirstErrorLine is the first line that names a failure and is not a
// stack frame. The first error is the cause; the last frame of a trace
// only says where the program noticed it. Of an error with a trace it is
// the layer that says what went wrong (causeIn). The line is quoted, never
// interpreted. internal/pipeline calls this function too, so the log
// line a message quotes is chosen in one place.
func FirstErrorLine(lines []string) string {
	if i := firstTroubleIndex(lines); i >= 0 {
		return causeIn(lines, i)
	}
	return ""
}

// isTroubleLine reports a line that names a failure and is not a stack
// frame.
func isTroubleLine(line string) bool {
	return IsErrorLine(line) && !stackFrame.MatchString(line)
}

// pythonFrame is the line of a Python trace that names a file; the line
// after it is that file's source ("raise ValueError(...)"), not an error,
// unless the file has no source to show and pythonError follows at once.
var (
	pythonFrame = regexp.MustCompile(`^File ".*", line \d+`)
	pythonError = regexp.MustCompile(`^(?:\w+\.)*[A-Z]\w*(?:: |$)`)
)

// pythonSource reports a line of source code inside a Python trace.
func pythonSource(lines []string, i int) bool {
	return i > 0 && pythonFrame.MatchString(strings.TrimSpace(lines[i-1])) &&
		!pythonError.MatchString(strings.TrimSpace(lines[i]))
}

// complaint matches what shells and small tools print when they fail,
// without any of the words of errorLine: "cp: can't stat 'a': No such
// file or directory", "db:5432 - no response", "server can't find db:
// NXDOMAIN". Healthy programs print some of these words too, so they are
// read only when nothing better is there.
var complaint = regexp.MustCompile(`(?i)\b(?:no such file or directory|` +
	`read-only file system|operation not permitted|not found|` +
	`no response|no space left on device|unavailable|giving up|` +
	`segmentation fault|(?:unknown|unrecognized|invalid) (?:shorthand )?` +
	`(?:flag|option|argument|command)|(?:can't|could not|couldn't) \w+)\b|` +
	failtext.NoSuchName + `|` + failtext.PortTaken)

// firstComplaint is the index of the first such line, or -1.
func firstComplaint(lines []string) int {
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if level, marked := lineLevel(line); marked && !level {
			continue
		}
		if complaint.MatchString(line) && !stackFrame.MatchString(line) &&
			!pythonSource(lines, i) {
			return i
		}
	}
	return -1
}
