package logclass

import (
	"hash/crc32"
	"strings"
)

// levelWeight is how often the level token is repeated, as the trainer
// does, so a bag of many n-grams still hears the level.
const levelWeight = 10

// tokens splits a normalised message into runs of [a-z_] and single
// other characters that are neither white space nor the digit 0.
func tokens(s string) [][]rune {
	var out [][]rune
	var run []rune
	flush := func() {
		if len(run) > 0 {
			out = append(out, run)
			run = nil
		}
	}
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || r == '_':
			run = append(run, r)
		case pySpace(r) || r == '0':
			flush()
		default:
			flush()
			out = append(out, []rune{r})
		}
	}
	flush()
	return out
}

// features are the hash buckets of a line: word unigrams and bigrams,
// character 3- to 5-grams of each word and the level token.
func features(line string, buckets uint32) []uint32 {
	words := tokens(norm(line))
	var names []string
	add := func(prefix string, parts ...string) {
		names = append(names, prefix+strings.Join(parts, " "))
	}
	for _, w := range words {
		add("w:", string(w))
	}
	for i := 1; i < len(words); i++ {
		add("b:", string(words[i-1]), string(words[i]))
	}
	for _, w := range words {
		x := append(append([]rune{'<'}, w...), '>')
		for n := 3; n <= 5; n++ {
			for i := 0; i+n <= len(x); i++ {
				names = append(names, "c:"+string(x[i:i+n]))
			}
		}
	}
	lvl := "l:" + level(line)
	for range levelWeight {
		names = append(names, lvl)
	}
	out := make([]uint32, len(names))
	for i, n := range names {
		out[i] = crc32.ChecksumIEEE([]byte(n)) % buckets
	}
	return out
}
