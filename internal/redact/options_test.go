package redact

import (
	"strings"
	"testing"
)

func resetOptions(t *testing.T) {
	t.Helper()
	t.Cleanup(func() { _ = Configure(DefaultOptions()) })
}

func TestConfigureExtraPatternRedacts(t *testing.T) {
	resetOptions(t)
	err := Configure(Options{Entropy: true, ExtraPatterns: []ExtraPattern{
		{Name: "acme", Pattern: `(?i)(\bacme[_-]key=)\S+`}}})
	if err != nil {
		t.Fatal(err)
	}
	got := Credentials("x acme-key=hello y")
	if got != "x acme-key=[redacted] y" {
		t.Errorf("got %q", got)
	}
}

func TestConfigureAllowKeepsEntropyHit(t *testing.T) {
	resetOptions(t)
	in := "ref " + tokAlnum32
	if got := Credentials(in); got == in {
		t.Fatalf("expected a hit before allow: %q", got)
	}
	if err := Configure(Options{Entropy: true,
		Allow: []string{`a8Xk[A-Za-z0-9]+`}}); err != nil {
		t.Fatal(err)
	}
	if got := Credentials(in); got != in {
		t.Errorf("allow did not keep: %q", got)
	}
}

func TestConfigureAllowNeverOverridesPatterns(t *testing.T) {
	resetOptions(t)
	err := Configure(Options{Entropy: true, Allow: []string{`.*`}})
	if err != nil {
		t.Fatal(err)
	}
	got := Credentials("password=hunter2xyz")
	if strings.Contains(got, "hunter2") {
		t.Errorf("allow overrode a pattern: %q", got)
	}
}

func TestConfigureRejectsBadOptions(t *testing.T) {
	resetOptions(t)
	many := make([]ExtraPattern, 21)
	for i := range many {
		many[i] = ExtraPattern{Name: "n", Pattern: "abc"}
	}
	for name, o := range map[string]Options{
		"bad regexp":  {ExtraPatterns: []ExtraPattern{{Pattern: "("}}},
		"empty match": {ExtraPatterns: []ExtraPattern{{Pattern: "a*"}}},
		"empty":       {ExtraPatterns: []ExtraPattern{{Pattern: " "}}},
		"too long": {ExtraPatterns: []ExtraPattern{
			{Pattern: strings.Repeat("a", 201)}}},
		"too many":  {ExtraPatterns: many},
		"bad allow": {Allow: []string{"["}},
	} {
		if err := Configure(o); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if !active().entropy {
		t.Error("a failed Configure changed the setting")
	}
}
