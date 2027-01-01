package logclass

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
)

// This file ports the trainer's text helpers (clean, level, norm) with
// the same behaviour; Python re and Go RE2 differ, so each pattern here
// is written for what the trainer's pattern matches.

var (
	ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	klog = regexp.MustCompile(
		`^[IWEF][0-9]{4} [0-9:.]+\s+[0-9]+ [^\]]+\] `)
	quotedMsg = regexp.MustCompile(
		`(?:^|\s)(?:msg|message|error|err)="((?:[^"\\]|\\.)*)"`)
	// quotedField is quotedMsg with the key: group 1 is the key, group
	// 2 the value.
	quotedField = regexp.MustCompile(
		`(?:^|\s)(msg|message|error|err)="((?:[^"\\]|\\.)*)"`)
	levelEq   = regexp.MustCompile(`\blevel=(\w+)`)
	levelKlog = regexp.MustCompile(`^([IWEF])[0-9]{4} `)
	levelWord = regexp.MustCompile(`\b(TRACE|DEBUG|INFO|NOTICE|WARN|` +
		`WARNING|ERROR|FATAL|CRITICAL|PANIC|SEVERE)\b`)
	// levelShort is a three-letter level in brackets, alone or after
	// the time, or bare before a space or bar at the start.
	levelShort = regexp.MustCompile(
		`^(?:\[(?:[^\[\]]*\s)?(VRB|DBG|INF|WRN|ERR|FTL)(?:\s*\]|\s+\[)` +
			`|(VRB|DBG|INF|WRN|ERR|FTL)[|\s]` +
			`|\d{4}-[^\[]{0,40}\[(VRB|DBG|INF|WRN|ERR|FTL)\s*\])`)
	digits = regexp.MustCompile(`\p{Nd}+`)
)

var messageKeys = []string{"msg", "message", "error", "err", "exception"}

var levelKeys = []string{"level", "severity", "lvl", "log.level",
	"levelname"}

var levelNames = map[string]string{"trace": "debug", "debug": "debug",
	"info": "info", "notice": "info", "log": "info", "i": "info",
	"warn": "warn", "warning": "warn", "w": "warn", "error": "error",
	"err": "error", "e": "error", "fatal": "fatal", "critical": "fatal",
	"panic": "fatal", "severe": "fatal", "f": "fatal", "crit": "fatal",
	"vrb": "debug", "dbg": "debug", "inf": "info", "wrn": "warn",
	"ftl": "fatal"}

// pySpace is what Python's \s and str.strip treat as white space.
func pySpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

func pyStrip(s string) string { return strings.TrimFunc(s, pySpace) }

// jsonObject decodes a line that is one JSON object.
func jsonObject(s string) (map[string]any, bool) {
	if !strings.HasPrefix(s, "{") {
		return nil, false
	}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var obj map[string]any
	if dec.Decode(&obj) != nil || dec.More() || obj == nil {
		return nil, false
	}
	return obj, true
}

// pyStr is Python's str() of a decoded JSON value.
func pyStr(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return "None"
	case bool:
		if x {
			return "True"
		}
		return "False"
	case json.Number:
		return x.String()
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// clean is the message of a line: the text of a JSON object's message
// keys, or of a quoted msg= field, without a klog prefix.
func clean(s string) string {
	s = pyStrip(ansi.ReplaceAllString(s, ""))
	if obj, ok := jsonObject(s); ok {
		var parts []string
		for _, k := range messageKeys {
			if v, has := obj[k]; has {
				parts = append(parts, pyStr(v))
			}
		}
		if len(parts) > 0 {
			s = strings.Join(parts, " ")
		}
	}
	if m := quotedMsg.FindStringSubmatch(s); m != nil {
		s = m[1]
	}
	return klog.ReplaceAllString(s, "")
}

// joinFields gives a logfmt line whose words are spread over several
// quoted message fields (msg="failed to start" error="no such host")
// one field that holds them all, joined in the order of messageKeys as
// a JSON line's are. clean, like the trainer's, reads only the first
// quoted field, and the parity test holds it to the trained model; so
// the fields are joined here, before clean, in the line Classify reads.
// The trainer joins them the same way (join_fields in
// tools/logmodel/fmt.py) for what it trains and scores on.
func joinFields(line string) string {
	found := quotedField.FindAllStringSubmatchIndex(line, -1)
	if len(found) < 2 {
		return line
	}
	values := map[string]string{}
	for _, m := range found {
		if key := line[m[2]:m[3]]; values[key] == "" {
			values[key] = line[m[4]:m[5]]
		}
	}
	var parts []string
	for _, key := range messageKeys {
		if value := values[key]; value != "" {
			parts = append(parts, value)
		}
	}
	if len(parts) < 2 {
		return line
	}
	first := found[0]
	return line[:first[4]] + strings.Join(parts, " ") + line[first[5]:]
}

// Message is the message of a line as Classify reads it: the text of a
// JSON object's message keys, or of a logfmt line's quoted message
// fields, without a klog prefix.
func Message(line string) string {
	return clean(joinFields(line))
}

// Level is the log level a line states ("debug", "info", "warn",
// "error" or "fatal"), as Classify reads it; "" when it states none.
func Level(line string) string {
	if lvl := level(line); lvl != "None" {
		return lvl
	}
	return ""
}

// level is the log level of a line ("info", "error", ...), or "None"
// when it states none.
func level(s string) string {
	s = pyStrip(ansi.ReplaceAllString(s, ""))
	raw, found := "", false
	if obj, ok := jsonObject(s); ok {
		for _, k := range levelKeys {
			if v, has := obj[k]; has {
				raw, found = pyStr(v), true
				break
			}
		}
	}
	if !found {
		raw, found = levelOf(s)
	}
	if !found {
		return "None"
	}
	if name, ok := levelNames[strings.ToLower(raw)]; ok {
		return name
	}
	return "None"
}

func levelOf(s string) (string, bool) {
	if m := levelEq.FindStringSubmatch(s); m != nil {
		return m[1], true
	}
	if m := levelKlog.FindStringSubmatch(s); m != nil {
		return m[1], true
	}
	if m := levelShort.FindStringSubmatch(s); m != nil {
		return m[1] + m[2] + m[3], true
	}
	head := s
	if r := []rune(s); len(r) > 60 {
		head = string(r[:60])
	}
	if m := levelWord.FindStringSubmatch(head); m != nil {
		return m[1], true
	}
	return "", false
}

// norm is the lower-cased message with every number written as 0.
func norm(s string) string {
	return digits.ReplaceAllString(strings.ToLower(clean(s)), "0")
}
