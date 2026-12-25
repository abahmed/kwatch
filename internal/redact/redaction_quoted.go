package redact

import (
	"regexp"
	"strings"
)

// quotedValue is a string in single or double quotes. One cut off before
// its closing quote runs to the end of its line.
const quotedValue = `(?:'(?:[^'\\]|\\.)*'|'[^\n]*|"(?:[^"\\]|\\.)*"|"[^\n]*)`

// quotedRedactions cover pairs the way programs print them: a Python dict
// ('password': 'x'), a Ruby or PHP hash ("password" => "x"), a YAML block
// and a password quoted in a sentence.
var quotedRedactions = []redactionRule{
	{pattern: regexp.MustCompile(
		`(?i)('` + secretKey + `'\s*(?::|=>)\s*|"` + secretKey +
			`"\s*=>\s*)(` + quotedValue + `|\d+)`,
	), placeholder: `'` + redacted + `'`, skip: skipDescriptiveQuoted,
		needs: secretNeeds},
	// The lines of a block scalar are the ones indented under its key.
	{pattern: regexp.MustCompile(
		`(?i)(\b` + secretKey + `:[ \t]*[|>][+-]?[ \t]*\n[ \t]+)` +
			`([^\n]+(?:\n[ \t]+[^\n]+)*)`,
	), placeholder: redacted, skip: skipDescriptiveKey,
		needs: secretNeeds},
	// "password 'x'" is also prose ("password 'field' is missing"), so
	// only a credential-looking word is redacted.
	{pattern: regexp.MustCompile(
		`(?i)(\b(?:password|passwd|passphrase)\s+)` +
			`('[^'\s]+'|"[^"\s]+")`,
	), placeholder: redacted, skip: skipQuotedProse,
		needs: []string{"pass"}},
	// The key name written as words, and the short form of password.
	{pattern: regexp.MustCompile(
		`(?i)(\b(?:api|access|secret|private|signing|auth) ` +
			`(?:key|token)\s*[:=]\s*)(` + secretValue + `)`,
	), placeholder: redacted, skip: skipQuotedProse,
		rebuildAt: rebuildKeyValueAt, needs: []string{"key", "token"}},
	{pattern: regexp.MustCompile(
		`(?i)((?:^|[^a-z0-9_.-])pw\s*[:=]\s*)(` + secretValue + `)`,
	), placeholder: redacted, skip: skipQuotedProse,
		rebuildAt: rebuildKeyValueAt, needs: []string{"pw"}},
}

// skipDescriptiveQuoted is skipDescriptiveOrCount for a key in single
// quotes.
func skipDescriptiveQuoted(groups []string) bool {
	bare := append([]string(nil), groups...)
	bare[1] = strings.TrimLeft(bare[1], `'`)
	return skipDescriptiveOrCount(bare)
}

// skipQuotedProse is skipProseWord for a value that may be in quotes.
func skipQuotedProse(groups []string) bool {
	return len(groups) < 3 ||
		!looksLikeCredential(strings.Trim(groups[2], `"'`))
}
