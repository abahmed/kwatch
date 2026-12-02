package config

import "github.com/abahmed/kwatch/internal/redact"

// RedactConfig tunes redaction. The defaults suit nearly everyone.
type RedactConfig struct {
	// Entropy redacts tokens that look random, such as keys in formats no
	// pattern knows. Default true; KWATCH_REDACT_ENTROPY overrides it.
	Entropy bool `yaml:"entropy"`
	// Allow lists patterns (matched against a whole token) whose tokens
	// the entropy rule keeps. Patterns never override a key or format
	// rule.
	Allow []string `yaml:"allow"`
	// ExtraPatterns are your own patterns: every match is redacted. The
	// first group, when present, stays visible. At most 20.
	ExtraPatterns []RedactPattern `yaml:"extraPatterns"`
}

// RedactPattern is one extra redaction pattern.
type RedactPattern struct {
	Name    string `yaml:"name"`
	Pattern string `yaml:"pattern"`
}

// RedactOptions is the redaction setting as the redact package reads it.
func (c *Config) RedactOptions() redact.Options {
	o := redact.Options{Entropy: c.Redact.Entropy, Allow: c.Redact.Allow}
	for _, p := range c.Redact.ExtraPatterns {
		o.ExtraPatterns = append(o.ExtraPatterns,
			redact.ExtraPattern{Name: p.Name, Pattern: p.Pattern})
	}
	return o
}
