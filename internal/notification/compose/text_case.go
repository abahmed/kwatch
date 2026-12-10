package compose

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func upperFirst(value string) string {
	// Ranging over a string steps by rune, so the first letter is cut
	// whole even when it takes several bytes ("élan", "über").
	for i := range value {
		if i > 0 {
			return strings.ToUpper(value[:i]) + value[i:]
		}
	}
	return strings.ToUpper(value)
}

// lowerFirst lower-cases the first letter, except in an acronym such
// as "TLS" or "DNS", which keeps its capitals.
func lowerFirst(value string) string {
	if value == "" || isAcronym(value) ||
		strings.HasPrefix(value, "Kubernetes") {
		return value
	}
	// Cut the first rune whole, as upperFirst does.
	for i := range value {
		if i > 0 {
			return strings.ToLower(value[:i]) + value[i:]
		}
	}
	return strings.ToLower(value)
}

func isAcronym(text string) bool {
	first, size := utf8.DecodeRuneInString(text)
	second, _ := utf8.DecodeRuneInString(text[size:])
	return size > 0 && unicode.IsUpper(first) && unicode.IsUpper(second)
}

// shape applies the edition to arranged sentences.
