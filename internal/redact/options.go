package redact

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
)

const (
	maxExtraPatterns  = 20
	maxAllowPatterns  = 50
	maxPatternLength  = 200
	extraPatternLabel = "redact.extraPatterns"
	allowPatternLabel = "redact.allow"
)

// ExtraPattern is an operator rule: every match is redacted. The first
// capture group, when present, stays visible, as in the built-in rules.
type ExtraPattern struct {
	Name    string
	Pattern string
}

// Options is the operator's redaction setting.
type Options struct {
	// Entropy turns high-entropy token detection on.
	Entropy bool
	// Allow keeps entropy hits that a pattern matches in full.
	Allow []string
	// ExtraPatterns are always redacted.
	ExtraPatterns []ExtraPattern
}

// DefaultOptions is what runs when Configure is never called.
func DefaultOptions() Options { return Options{Entropy: true} }

type settings struct {
	entropy bool
	allow   []*regexp.Regexp
	extra   []redactionRule
	// names are object names the entropy rule keeps for one call
	// (keeping); never part of the installed setting.
	names []string
}

var defaultSettings = &settings{entropy: true}

var current atomic.Pointer[settings]

func active() *settings {
	if s := current.Load(); s != nil {
		return s
	}
	return defaultSettings
}

// Configure installs the operator's setting for every entry point. A bad
// pattern is an error and leaves the previous setting in place, so the
// caller can refuse to start.
func Configure(o Options) error {
	s, err := compile(o)
	if err != nil {
		return err
	}
	current.Store(s)
	return nil
}

// Validate checks o the way Configure does, without installing it.
func Validate(o Options) error {
	_, err := compile(o)
	return err
}

func compile(o Options) (*settings, error) {
	if len(o.ExtraPatterns) > maxExtraPatterns {
		return nil, fmt.Errorf("%s: at most %d patterns",
			extraPatternLabel, maxExtraPatterns)
	}
	if len(o.Allow) > maxAllowPatterns {
		return nil, fmt.Errorf("%s: at most %d patterns",
			allowPatternLabel, maxAllowPatterns)
	}
	s := &settings{entropy: o.Entropy}
	for i, p := range o.ExtraPatterns {
		re, err := compilePattern(p.Pattern, false)
		if err != nil {
			return nil, fmt.Errorf("%s[%d] %q: %w",
				extraPatternLabel, i, p.Name, err)
		}
		s.extra = append(s.extra, redactionRule{
			pattern: re, placeholder: redacted})
	}
	for i, p := range o.Allow {
		re, err := compilePattern(p, true)
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", allowPatternLabel, i, err)
		}
		s.allow = append(s.allow, re)
	}
	return s, nil
}

// compilePattern compiles user text. wrap, when set, makes it a
// full-match pattern.
func compilePattern(p string, wrap bool) (*regexp.Regexp, error) {
	if strings.TrimSpace(p) == "" {
		return nil, fmt.Errorf("pattern is empty")
	}
	if len(p) > maxPatternLength {
		return nil, fmt.Errorf("pattern is longer than %d characters",
			maxPatternLength)
	}
	if wrap {
		p = `\A(?:` + p + `)\z`
	}
	re, err := regexp.Compile(p)
	if err != nil {
		return nil, err
	}
	if !wrap && re.MatchString("") {
		return nil, fmt.Errorf("pattern matches the empty string")
	}
	return re, nil
}

func (s *settings) allowed(token string) bool {
	if slices.Contains(s.names, token) || isKnownName(token) {
		return true
	}
	for _, re := range s.allow {
		if re.MatchString(token) {
			return true
		}
	}
	return false
}
