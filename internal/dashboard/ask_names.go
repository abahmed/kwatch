package dashboard

import (
	"regexp"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/question"
)

// correct reads a mistyped word as the one known name close to it: one
// letter off for 5 to 7 letters, two from 8, with the same first
// letter. A word of the language is never changed.
func (n askNames) correct(
	a *askSubject, words []string, known func(string) bool,
) []string {
	for i, w := range words {
		if len(w) < 5 || known(w) || partWords[w] {
			continue
		}
		near := n.near(w)
		switch {
		case len(near) == 1:
			words[i] = near[0]
			n.take(a, near[0])
			a.corrected = true
			return words
		case len(near) > 1:
			a.choices, a.typed = near, w
			return words
		}
	}
	return words
}

func (n askNames) near(w string) []string {
	reach := 1
	if len(w) >= 8 {
		reach = 2
	}
	var out []string
	add := func(name string) {
		if name != "default" && name[0] == w[0] &&
			question.Distance(w, name) <= reach &&
			!slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	for name := range n.workloads {
		add(name)
	}
	for name := range n.spaces {
		add(name)
	}
	slices.Sort(out)
	return out
}

// complete reads a name kwatch does not have as the one name it is a part
// of, so that "checkout" is checkout-api; of several, kwatch asks which.
func (n askNames) complete(a *askSubject, words []string) {
	i := slices.Index(words, a.unknown)
	if a.unknown == "" || i < 0 {
		return
	}
	names := n.holding(a.unknown, a.namespace)
	switch {
	case len(names) == 1:
		if n.take(a, names[0]) {
			words[i] = names[0]
			a.unknown, a.corrected = "", true
		}
	case len(names) > 1:
		a.choices, a.typed, a.unknown = names, a.unknown, ""
	}
}

// holding returns the names w is a part of, else those with a part one
// letter off; the ones that start with it come first. A name that only
// adds to another one of them, as a Job's does to its CronJob's, is left
// out.
func (n askNames) holding(w, namespace string) []string {
	var same, close []string
	add := func(name string) {
		parts := strings.Split(name, "-")
		if len(parts) < 2 {
			return
		}
		if strings.Contains("-"+name+"-", "-"+w+"-") {
			same = append(same, name)
		} else if slices.ContainsFunc(parts, func(part string) bool {
			return len(w) >= 5 && len(part) >= 5 && part[0] == w[0] &&
				question.Distance(w, part) <= 1
		}) {
			close = append(close, name)
		}
	}
	for name, ids := range n.workloads {
		for _, id := range ids {
			if namespace == "" || id.Namespace == namespace {
				add(name)
				break
			}
		}
	}
	if namespace == "" {
		for name := range n.spaces {
			if len(n.workloads[name]) == 0 {
				add(name)
			}
		}
	}
	if len(same) == 0 {
		same = close
	}
	slices.Sort(same)
	var out []string
	for _, name := range same {
		if !slices.ContainsFunc(out, func(short string) bool {
			return strings.HasPrefix(name, short+"-")
		}) {
			out = append(out, name)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int {
		return startsWith(b, w) - startsWith(a, w)
	})
	return out
}

func startsWith(name, w string) int {
	if strings.HasPrefix(name, w+"-") {
		return 1
	}
	return 0
}

// whichName asks which of the close names is meant. Each choice is the
// question again with that name in it.
func (q asked) whichName(text string, out *AskResponse) {
	names := q.subject.choices
	out.Sure = false
	out.Answer = "Do you mean " + eitherOf(names) + "?"
	if len(names) > 3 {
		out.Answer = "Do you mean " + strings.Join(names[:3], ", ") +
			" or another one? Type its full name."
	}
	typed, err := regexp.Compile(`(?i)\b` +
		regexp.QuoteMeta(q.subject.typed) + `\b`)
	if err != nil {
		return
	}
	for _, name := range names[:min(len(names), 3)] {
		at := typed.FindStringIndex(text)
		if at == nil {
			return
		}
		out.Choices = append(out.Choices, AskChoice{Text: name,
			Question: text[:at[0]] + name + text[at[1]:]})
	}
}
