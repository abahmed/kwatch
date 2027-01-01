package kube

import (
	"encoding/json"
	"strings"
)

// maxLogLine bounds one log line kept from a read. Most lines are far
// shorter; a structured one carries its context fields before the error,
// and a nested error says its cause last.
const maxLogLine = 512

// jsonKeptKeys are the fields a long JSON log line keeps, in this order:
// its level, then what it says went wrong, as logclass reads them.
var jsonKeptKeys = []string{"level", "severity", "lvl", "log.level",
	"levelname", "msg", "message", "error", "err", "exception",
	"error.type", "error.message"}

// logLine bounds one log line to about maxLogLine bytes. A long JSON line
// keeps only its level and message fields (jsonGist); a line still too
// long, or any other, loses its middle: what failed is at the start, why
// it failed at the end.
func logLine(line string) string {
	if len(line) <= maxLogLine {
		return line
	}
	if gist, ok := jsonGist(line); ok {
		line = gist
	}
	return clipMiddle(line, maxLogLine)
}

// jsonGist is a JSON log line with only the fields jsonKeptKeys names,
// as written. ok is false for a line that is no JSON object, or that has
// none of them.
func jsonGist(line string) (string, bool) {
	if !strings.HasPrefix(line, "{") {
		return "", false
	}
	dec := json.NewDecoder(strings.NewReader(line))
	var fields map[string]json.RawMessage
	if dec.Decode(&fields) != nil || dec.More() {
		return "", false
	}
	var b strings.Builder
	for _, key := range jsonKeptKeys {
		value, ok := fields[key]
		if !ok {
			continue
		}
		if b.Len() == 0 {
			b.WriteByte('{')
		} else {
			b.WriteByte(',')
		}
		b.WriteString(`"` + key + `":`)
		b.Write(value)
	}
	if b.Len() == 0 {
		return "", false
	}
	b.WriteByte('}')
	return b.String(), true
}
