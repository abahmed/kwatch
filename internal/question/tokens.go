package question

import (
	"strings"
	"unicode"
)

const (
	startToken = 50281
	endToken   = 50282
	maxTokens  = 48
)

// tokenizer cuts text into the pieces the model knows (byte pairs).
type tokenizer struct {
	ids   map[string]int
	ranks map[string]int
	bytes [256]string
}

func newTokenizer(vocab, merges []string) *tokenizer {
	t := &tokenizer{ids: make(map[string]int, len(vocab)),
		ranks: make(map[string]int, len(merges))}
	for i, v := range vocab {
		t.ids[v] = i
	}
	for i, m := range merges {
		t.ranks[m] = i
	}
	next := rune(256)
	for b := range 256 {
		r := rune(b)
		if b <= 32 || b >= 127 && b <= 160 || b == 173 {
			r, next = next, next+1
		}
		t.bytes[b] = string(r)
	}
	return t
}

func (t *tokenizer) encode(text string) []int {
	ids := []int{startToken}
	for _, w := range splitWords(text) {
		ids = append(ids, t.pieces(w)...)
	}
	if len(ids) > maxTokens-1 {
		ids = ids[:maxTokens-1]
	}
	return append(ids, endToken)
}

// splitWords cuts text into runs of letters, digits or other signs,
// each with the space before it. Cleaned text has single spaces only.
func splitWords(text string) []string {
	class := func(r rune) int {
		switch {
		case unicode.IsLetter(r):
			return 1
		case unicode.IsNumber(r):
			return 2
		}
		return 3
	}
	var out []string
	for i, word := range strings.Split(text, " ") {
		cur, last := "", 0
		if i > 0 {
			cur = " "
		}
		for _, r := range word {
			if c := class(r); last != 0 && c != last {
				out, cur, last = append(out, cur), "", c
			} else {
				last = c
			}
			cur += string(r)
		}
		if cur != "" {
			out = append(out, cur)
		}
	}
	return out
}

func (t *tokenizer) pieces(word string) []int {
	parts := make([]string, 0, len(word))
	for i := range len(word) {
		parts = append(parts, t.bytes[word[i]])
	}
	for len(parts) > 1 {
		at, best := -1, len(t.ranks)
		for i := range len(parts) - 1 {
			r, ok := t.ranks[parts[i]+" "+parts[i+1]]
			if ok && r < best {
				at, best = i, r
			}
		}
		if at < 0 {
			break
		}
		parts[at] += parts[at+1]
		parts = append(parts[:at+1], parts[at+2:]...)
	}
	ids := make([]int, 0, len(parts))
	for _, p := range parts {
		if id, ok := t.ids[p]; ok {
			ids = append(ids, id)
		}
	}
	return ids
}
