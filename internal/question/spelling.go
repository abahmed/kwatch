package question

import (
	"regexp"
	"strings"
)

var (
	quotes   = strings.NewReplacer("'", "", "’", "")
	signs    = regexp.MustCompile(`[^\pL\pN_\-]+`)
	vowels   = strings.NewReplacer("a", "", "e", "", "i", "", "o", "", "u", "")
	allAlpha = regexp.MustCompile(`^[a-z]+$`)
)

// plain is text in small letters, without signs.
func plain(text string) string {
	text = quotes.Replace(strings.ToLower(text))
	return strings.TrimSpace(signs.ReplaceAllString(text, " "))
}

type speller struct {
	short map[string]string
	good  map[string]int
	known map[string]bool
	// byFirst holds the good words by their first letter.
	byFirst map[byte][]string
}

func newSpeller(h *header) *speller {
	s := &speller{short: h.Short, good: h.Good,
		known:   make(map[string]bool, len(h.Words)+len(h.Good)),
		byFirst: map[byte][]string{}}
	for _, w := range h.Words {
		s.known[w] = true
	}
	for w := range h.Good {
		s.known[w] = true
		s.byFirst[w[0]] = append(s.byFirst[w[0]], w)
	}
	return s
}

// Known reports a word the model knows as written: not a mistyped name.
func (r *Reader) Known(w string) bool { return r.spell.known[w] }

// Distance counts the letters to insert, delete, replace or swap.
func Distance(a, b string) int { return distance(a, b) }

// fix returns the word meant by w, or w itself.
func (s *speller) fix(w string) string {
	if long, ok := s.short[w]; ok {
		return long
	}
	if len(w) < 4 || s.known[w] || !allAlpha.MatchString(w) {
		return w
	}
	reach, limit := 2, 1.5
	if len(w) < 6 {
		reach, limit = 1, 1
	}
	best, bestAt := w, 99.0
	bones := vowels.Replace(w)
	for _, g := range s.byFirst[w[0]] {
		if len(g) > len(w)+reach || len(w) > len(g)+reach {
			continue
		}
		d := float64(distance(w, g))
		if vowels.Replace(g) == bones {
			d -= .5
		}
		if d > limit || d > bestAt {
			continue
		}
		if d < bestAt || s.better(g, best) {
			best, bestAt = g, d
		}
	}
	return best
}

func (s *speller) better(a, b string) bool {
	if s.good[a] != s.good[b] {
		return s.good[a] > s.good[b]
	}
	return a < b
}

// distance counts the letters to insert, delete, replace or swap.
func distance(a, b string) int {
	var before []int
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			same := prev[j-1]
			if a[i-1] != b[j-1] {
				same++
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, same)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				cur[j] = min(cur[j], before[j-2]+1)
			}
		}
		before, prev = prev, cur
	}
	return prev[len(b)]
}
