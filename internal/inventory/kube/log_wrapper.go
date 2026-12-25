package kube

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/failtext"
)

// A framework may announce that it failed before it says why: Spring
// Boot writes "Error starting ApplicationContext.", an ERROR line with
// no message, a banner, and only then "Port 8080 was already in use."

var portTaken = regexp.MustCompile(failtext.PortTaken)

// saysNothing reports a logged line with an empty message.
func saysNothing(line string) bool {
	line = strings.TrimSpace(line) + " "
	return strings.TrimSpace(logHeader.ReplaceAllString(line, "")) == ""
}

// portTakenAfter is the line after lines[first] that says a port was
// taken, or first. Such a line is not a consequence of another failure,
// so it is the reason itself. A line with a lower level than error is
// about a port the program could do without.
func portTakenAfter(lines []string, first int) int {
	if portTaken.MatchString(strings.ToLower(lines[first])) {
		return first
	}
	for i := first + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		isError, marked := lineLevel(line)
		if (isError || !marked) &&
			portTaken.MatchString(strings.ToLower(line)) {
			return i
		}
	}
	return first
}
