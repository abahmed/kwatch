package logclass

import (
	"strings"
	"testing"
)

func TestClassifyKeepsOnlyTheFirstCharactersOfALongLineInTheCache(t *testing.T) {
	line := "Error: required environment variable STRIPE_KEY is not set " +
		strings.Repeat("x", 50*maxLine)

	Classify(line)

	cacheMu.Lock()
	defer cacheMu.Unlock()
	for key := range cached {
		if len([]rune(key)) > maxLine {
			t.Fatalf("cache key holds %d runes, want at most %d",
				len([]rune(key)), maxLine)
		}
	}
}
