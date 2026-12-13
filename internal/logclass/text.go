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
	levelEq   = regexp.MustCompile(`\blevel=(\w+)`)
	levelKlog = regexp.MustCompile(`^([IWEF])[0-9]{4} `)
	levelWord = regexp.MustCompile(`\b(TRACE|DEBUG|INFO|NOTICE|WARN|` +
		`WARNING|ERROR|FATAL|CRITICAL|PANIC|SEVERE)\b`)
	digits = regexp.MustCompile(`\p{Nd}+`)
)

var messageKeys = []string{"msg", "message", "error", "err", "exception"}

var levelKeys = []string{"level", "severity", "lvl", "log.level",
	"levelname"}

var levelNames = map[string]string{"trace": "debug", "debug": "debug",
	"info": "info", "notice": "info", "log": "info", "i": "info",
	"warn": "warn", "warning": "warn", "w": "warn", "error": "error",
	"err": "error", "e": "error", "fatal": "fatal", "critical": "fatal",
	"panic": "fatal", "severe": "fatal", "f": "fatal", "crit": "fatal"}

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
