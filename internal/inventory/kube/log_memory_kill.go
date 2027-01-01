package kube

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
)

// The kernel kills a container out of memory without the program saying
// why. A warning or info line of that run is no reason for the kill, so
// only an error line is ever quoted for it.

// reasonMemoryKill is the reason the kubelet gives a container the
// kernel killed out of memory.
const reasonMemoryKill = "OOMKilled"

// MemoryKilled reports a container whose last or current state is an
// out-of-memory kill.
func MemoryKilled(e inventory.Entity) bool {
	for _, key := range []string{AttrLastReason, AttrStateReason} {
		if v, ok := e.Attribute(key); ok &&
			v.Value.AsText() == reasonMemoryKill {
			return true
		}
	}
	return false
}

// BelowError reports a line the program marks as less than an error.
func BelowError(line string) bool {
	level := levelWord(line)
	isError, _ := levelIsError(level)
	return level != "" && !isError
}

// QuotableLines is the lines of e's run one of which may be quoted as
// its failure: all of them, but for a memory kill none marked below
// error.
func QuotableLines(e inventory.Entity, lines []string) []string {
	if !MemoryKilled(e) {
		return lines
	}
	var out []string
	for _, line := range lines {
		if !BelowError(line) {
			out = append(out, line)
		}
	}
	return out
}

// QuotableText is QuotableLines for a termination message.
func QuotableText(e inventory.Entity, text string) string {
	lines := QuotableLines(e, strings.Split(text, "\n"))
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// QuotableExcerpt is ErrorExcerpt of e's run. A memory kill shows only
// its error lines, and nothing without one.
func QuotableExcerpt(e inventory.Entity, lines []string) []string {
	if !MemoryKilled(e) {
		return ErrorExcerpt(lines)
	}
	var errors []string
	for _, line := range QuotableLines(e, lines) {
		if IsErrorLine(line) && !isFrameLine(line) {
			errors = append(errors, line)
		}
	}
	return errors[max(len(errors)-maxLogExcerpt, 0):]
}
