package logclass

import (
	"regexp"
	"strings"
)

// maxLine is how much of a line is read.
const maxLine = 4000

var frame = regexp.MustCompile(`(?i)^(` +
	`at [\pL\pN_$.<>/]+[\pL\pN_$<>]\(.*\)` +
	`|at [\pL\pN_$.<>/]+\.(java|kt|scala|js|ts|cs):\d+` +
	`|at .*\((/|[a-z]:).*:\d+(:\d+)?\)` +
	`|file ".*", line \d+` +
	`|goroutine \d+ \[` +
	`|[\pL\pN_./-]+\.go:\d+( \+0x[0-9a-f]+)?$` +
	"|note: run with `?rust_backtrace" +
	`|\.\.\. \d+ more$` +
	`|caused by: *$` +
	`|traceback \(most recent call last\):$` +
	`|\+ \S)`)

var letters = regexp.MustCompile(`[\pL\p{Nl}\p{No}]{2,}`)

var camel = regexp.MustCompile(`[a-z][A-Z]`)

// stopWords are the words a thin line is allowed to hold: level words
// and placeholders say nothing.
var stopWords = map[string]bool{"level": true, "lvl": true,
	"error": true, "err": true, "info": true, "warn": true,
	"warning": true, "debug": true, "fatal": true, "severity": true,
	"msg": true, "message": true, "null": true, "none": true,
	"true": true, "false": true, "nil": true, "undefined": true}

// isFrame reports a stack frame or trace marker.
func isFrame(line string) bool {
	return frame.MatchString(strings.ToLower(pyStrip(clean(line))))
}

// isThin reports a line with fewer than two distinct words besides the
// level words and no CamelCase word: "null", "level=error", "x".
func isThin(line string) bool {
	plain := ansi.ReplaceAllString(line, "")
	if r := []rune(line); len(r) > maxLine {
		plain = string([]rune(plain)[:min(maxLine, len([]rune(plain)))])
		if i := strings.LastIndex(plain, " "); i >= 0 {
			plain = plain[:i]
		}
	}
	words := map[string]bool{}
	for _, w := range letters.FindAllString(plain, -1) {
		if w = strings.ToLower(w); !stopWords[w] {
			words[w] = true
		}
	}
	return len(words) < 2 && !camel.MatchString(plain)
}

// gated reports a line the model never reads.
func gated(line string) bool {
	if isFrame(line) || isThin(line) {
		return true
	}
	lvl := level(line)
	return lvl == "info" || lvl == "debug"
}
