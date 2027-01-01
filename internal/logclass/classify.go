package logclass

import (
	"strings"
	"sync"
)

var (
	loadOnce sync.Once
	loaded   *Model
	loadErr  error
)

// Default is the model embedded in the binary.
func Default() (*Model, error) {
	loadOnce.Do(func() { loaded, loadErr = Parse(modelBytes) })
	return loaded, loadErr
}

// Scores are the model's probabilities per class for a line, after the
// gates: a gated line scores 1 for Unknown. It is what the parity test
// compares with the trainer.
func (m *Model) Scores(line string) map[Class]float32 {
	out := make(map[Class]float32, len(m.classes))
	if gated(line) {
		for _, c := range m.classes {
			out[c] = 0
		}
		out[Unknown] = 1
		return out
	}
	// Only the first maxLine characters are read; the gates judge
	// the whole line.
	if r := []rune(line); len(r) > maxLine {
		line = string(r[:maxLine])
	}
	for i, p := range m.probabilities(features(line, m.buckets)) {
		out[m.classes[i]] = p
	}
	return out
}

// Classify names the cause a line states, with the model's confidence.
// It reports false for a gated line, for Unknown and for a score under
// the class's threshold. A logfmt line's quoted message fields are read
// together (joinFields).
func (m *Model) Classify(line string) (Class, float32, bool) {
	best, top := Unknown, float32(-1)
	for c, p := range m.Scores(joinFields(line)) {
		if p > top || (p == top && c < best) {
			best, top = c, p
		}
	}
	if best == Unknown {
		return Unknown, top, false
	}
	for i, c := range m.classes {
		if c == best && top < m.threshold[i] {
			return Unknown, top, false
		}
	}
	return best, top, true
}

// maxCached bounds the lines remembered; the same line returns in every
// round, so a small cache saves nearly every run of the model.
const maxCached = 2048

type answer struct {
	class Class
	score float32
	ok    bool
}

var (
	cacheMu sync.Mutex
	cached  = map[string]answer{}
)

// Classify uses the embedded model and remembers its answers. A model
// that cannot be read says nothing, so a broken build never invents a
// cause.
func Classify(line string) (Class, float32, bool) {
	// Only the first maxLine characters count, and only they are kept
	// as the cache key, so a huge line holds no more memory than a long
	// one.
	line = clip(line)
	cacheMu.Lock()
	a, hit := cached[line]
	cacheMu.Unlock()
	if hit {
		return a.class, a.score, a.ok
	}
	m, err := Default()
	if err != nil {
		return Unknown, 0, false
	}
	a.class, a.score, a.ok = m.Classify(line)
	cacheMu.Lock()
	if len(cached) >= maxCached {
		clear(cached)
	}
	cached[line] = a
	cacheMu.Unlock()
	return a.class, a.score, a.ok
}

// clip cuts a line to its first maxLine characters, at a word end like
// the thin gate does, so the cut never makes a new word.
func clip(line string) string {
	r := []rune(line)
	if len(r) <= maxLine {
		return line
	}
	cut := string(r[:maxLine])
	if i := strings.LastIndex(cut, " "); i >= 0 {
		cut = cut[:i]
	}
	return cut
}
