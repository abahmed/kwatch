package question

import (
	"regexp"
	"sync"
)

// Pattern is a regular expression compiled when it is first used. The
// question box has some hundreds of them, and a kwatch nobody asks
// anything should not hold them in memory.
type Pattern struct {
	text string
	once sync.Once
	re   *regexp.Regexp
}

// Words returns the pattern of text. Text that does not compile panics at
// the first use, as regexp.MustCompile does at the start.
func Words(text string) *Pattern { return &Pattern{text: text} }

func (p *Pattern) get() *regexp.Regexp {
	p.once.Do(func() { p.re = regexp.MustCompile(p.text) })
	return p.re
}

// MatchString reports whether s holds the pattern.
func (p *Pattern) MatchString(s string) bool {
	return p.get().MatchString(s)
}

// FindString returns the first match in s.
func (p *Pattern) FindString(s string) string {
	return p.get().FindString(s)
}

// FindStringIndex returns where the first match in s starts and ends.
func (p *Pattern) FindStringIndex(s string) []int {
	return p.get().FindStringIndex(s)
}

// FindStringSubmatch returns the first match in s with its groups.
func (p *Pattern) FindStringSubmatch(s string) []string {
	return p.get().FindStringSubmatch(s)
}

// FindAllStringSubmatchIndex returns where at most n matches in s and
// their groups start and end.
func (p *Pattern) FindAllStringSubmatchIndex(s string, n int) [][]int {
	return p.get().FindAllStringSubmatchIndex(s, n)
}

// ReplaceAllString replaces every match in s with text.
func (p *Pattern) ReplaceAllString(s, text string) string {
	return p.get().ReplaceAllString(s, text)
}

// ReplaceAllStringFunc replaces every match in s with what f makes of it.
func (p *Pattern) ReplaceAllStringFunc(
	s string, f func(string) string,
) string {
	return p.get().ReplaceAllStringFunc(s, f)
}
