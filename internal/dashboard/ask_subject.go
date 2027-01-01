package dashboard

import (
	"regexp"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
)

// subjectKinds are what a question can name.
var subjectKinds = []inventory.Kind{kube.KindDeployment,
	kube.KindStatefulSet, kube.KindDaemonSet, kube.KindCronJob,
	kube.KindJob, kube.KindService, kube.KindNode}

// askNames are the names a question can be about.
type askNames struct {
	// workloads maps a small-letter name to the objects named so.
	workloads map[string][]inventory.EntityID
	spaces    map[string]string
}

// askSubject is what a question is about; the zero value is the cluster.
type askSubject struct {
	name      string
	namespace string
	ids       []inventory.EntityID
	// unknown is a word that looks like a name kwatch does not have.
	unknown string
	// corrected is set when a mistyped name was read as this one, and
	// choices when it is close to several.
	corrected bool
	choices   []string
}

func (a askSubject) whole() bool {
	return a.name == "" && a.namespace == ""
}

// label names the subject in an answer.
func (a askSubject) label() string {
	switch {
	case a.whole():
		return "the cluster"
	case a.name == "":
		return "namespace " + a.namespace
	case a.namespace != "":
		return a.namespace + "/" + a.name
	}
	return a.name
}

func (s *Server) askNames(items []incident.Incident) askNames {
	n := askNames{workloads: map[string][]inventory.EntityID{},
		spaces: map[string]string{}}
	var model inventory.Reader
	if m := s.sources.model.Load(); m != nil {
		model = *m
	}
	covers := s.opts.Scope.over(model)
	if model != nil {
		for _, id := range model.Entities(kube.KindNamespace) {
			if covers(id.Name) {
				n.spaces[strings.ToLower(id.Name)] = id.Name
			}
		}
		for _, kind := range subjectKinds {
			for _, id := range model.Entities(kind) {
				n.add(id, covers)
			}
		}
	}
	if model != nil {
		// A ConfigMap is asked about by a name no workload has; a plain
		// word such as "config" stays a word.
		for _, id := range model.Entities(kube.KindConfigMap) {
			key := strings.ToLower(id.Name)
			if strings.Contains(key, "-") && key != "kube-root-ca.crt" &&
				!slices.ContainsFunc(n.workloads[key],
					func(o inventory.EntityID) bool {
						return o.Kind != kube.KindConfigMap
					}) {
				n.add(id, covers)
			}
		}
	}
	// Deleted objects still have their incidents.
	for _, p := range items {
		if slices.Contains(subjectKinds, p.Root.Kind) {
			n.add(p.Root, covers)
		}
		if ns := p.Root.Namespace; ns != "" && covers(ns) {
			n.spaces[strings.ToLower(ns)] = ns
		}
	}
	return n
}

func (n askNames) add(id inventory.EntityID, covers func(string) bool) {
	if id.Namespace != "" && !covers(id.Namespace) {
		return
	}
	if id.Name == "kubernetes" && id.Namespace == "default" {
		// Every cluster has this Service; the word means Kubernetes.
		return
	}
	key := strings.ToLower(id.Name)
	if !slices.Contains(n.workloads[key], id) {
		n.workloads[key] = append(n.workloads[key], id)
	}
}

// kindOfWord tells the model which words are names.
func (n askNames) kindOfWord(a askSubject) func(string) string {
	return func(w string) string {
		switch {
		case w == "kwatch":
			// The model knows what kwatch is; any other name is one
			// service like the next.
			return ""
		case len(n.workloads[w]) > 0 || (w == a.unknown && w != ""):
			return question.NameService
		case n.spaces[w] != "" && w != "default":
			return question.NameNamespace
		}
		return ""
	}
}

// askWords are the question's words, small, without the signs around
// them.
func askWords(text string) []string {
	text = strings.NewReplacer("'s ", " ", "’s ", " ", "/", " / ").
		Replace(strings.ToLower(text) + " ")
	var out []string
	for _, w := range strings.Fields(text) {
		w = strings.Trim(w, `.,;:!?"'()[]{}<>`)
		if w != "" {
			out = append(out, w)
		}
	}
	return out
}

// subjectOf finds the named workload and namespace, longest name first;
// names typed with spaces for hyphens count. spoken is the text with
// each found name written as kwatch writes it.
func (n askNames) subjectOf(
	text string, known func(string) bool,
) (a askSubject, spoken string) {
	words := askWords(text)
	for size := 4; size > 0; size-- {
		for i := 0; i+size <= len(words); i++ {
			name := strings.Join(words[i:i+size], "-")
			if size == 1 && n.justAWord(words, i) || !n.take(&a, name) {
				continue
			}
			words = slices.Replace(words, i, i+size, name)
		}
	}
	if a.name == "" && a.namespace == "" {
		words = n.correct(&a, words, known)
	}
	if a.name == "" && len(a.choices) == 0 && !a.corrected {
		a.unknown = unknownName(words, n)
	}
	a.narrow()
	return a, strings.Join(words, " ")
}

// justAWord reports a namespace's name used as a word: "what does the data
// say" is not about namespace data, "the data namespace" is.
func (n askNames) justAWord(words []string, i int) bool {
	if words[i] == "kwatch" && n.spokenTo(words, i) {
		return true
	}
	if n.spaces[words[i]] == "" || len(n.workloads[words[i]]) > 0 ||
		i == 0 || !determiners[words[i-1]] {
		return false
	}
	return i+1 == len(words) || !strings.HasPrefix(words[i+1], "namespace") &&
		words[i+1] != "ns"
}

// spokenTo reports kwatch named as the one who is asked ("can kwatch tell
// me who restarted web", "kwatch says all is fine"), not as a workload.
func (n askNames) spokenTo(words []string, i int) bool {
	return i > 0 && addressing[words[i-1]] ||
		i+1 < len(words) && speaking[words[i+1]]
}

var (
	addressing = map[string]bool{"can": true, "could": true, "does": true,
		"did": true, "will": true, "would": true, "should": true,
		"hey": true, "hi": true, "hello": true, "thanks": true,
		"dear": true, "ok": true, "please": true}
	speaking = map[string]bool{"say": true, "says": true, "said": true,
		"tell": true, "tells": true, "told": true, "show": true,
		"shows": true, "know": true, "knows": true, "think": true,
		"thinks": true, "report": true, "reports": true, "can": true,
		"please": true, "alert": true, "alerts": true, "alerted": true}
)

var determiners = map[string]bool{"the": true, "this": true, "that": true,
	"these": true, "my": true, "our": true, "your": true, "any": true,
	"no": true, "some": true, "more": true, "all": true}

// nameless is text in lower case with the names found in it written as
// "it": the words of a name such as cert-box say nothing about what is
// asked.
func (a askSubject) nameless(text string) string {
	text = strings.ToLower(text)
	for _, name := range []string{a.name, a.namespace} {
		if name == "" {
			continue
		}
		typed := strings.ReplaceAll(
			regexp.QuoteMeta(strings.ToLower(name)), "-", `[-\s]+`)
		text = regexp.MustCompile(`(^|[^\w-])`+typed+`($|[^\w-])`).
			ReplaceAllString(text, "${1}it${2}")
	}
	return text
}

// take records name as the namespace or the workload asked about.
func (n askNames) take(a *askSubject, name string) bool {
	ids, ns := n.workloads[name], n.spaces[name]
	switch {
	case ns != "" && len(ids) == 0 && a.namespace == "" &&
		name != "default":
		a.namespace = ns
	case len(ids) > 0 && a.name == "":
		a.name, a.ids = ids[0].Name, ids
	default:
		return false
	}
	return true
}

// narrow keeps the objects of the named namespace, and names the
// namespace when only one holds the name.
func (a *askSubject) narrow() {
	if a.name == "" {
		return
	}
	var spaces []string
	var kept []inventory.EntityID
	for _, id := range a.ids {
		if a.namespace != "" && id.Namespace != a.namespace {
			continue
		}
		kept = append(kept, id)
		if !slices.Contains(spaces, id.Namespace) {
			spaces = append(spaces, id.Namespace)
		}
	}
	a.ids = kept
	if len(spaces) == 1 {
		a.namespace = spaces[0]
	}
}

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
			a.choices = near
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

// plainHyphens are hyphenated words that name nothing.
var plainHyphens = map[string]bool{"up-to-date": true, "roll-back": true,
	"re-deploy": true, "over-night": true, "week-end": true,
	"crash-looping": true, "crash-loop": true, "post-mortem": true,
	"follow-up": true, "on-call": true, "auto-scaling": true,
	"read-only": true, "end-to-end": true, "so-called": true,
	"real-time": true, "e-mail": true, "out-of-memory": true,
	"not-ready": true, "self-healing": true, "stand-up": true,
	// The words Kubernetes and Helm themselves write.
	"back-off": true, "pending-install": true, "pending-upgrade": true,
	"pending-rollback": true, "read-write": true, "non-zero": true,
	"in-cluster": true, "cluster-wide": true, "multi-attach": true}

var nameAfter = map[string]bool{"service": true, "deployment": true,
	"app": true, "namespace": true, "workload": true}

// partWords name a part of a system. When no workload is called so, the
// answer must not be about the whole cluster instead.
var partWords = map[string]bool{"database": true, "db": true,
	"cache": true, "frontend": true, "backend": true,
	"website": true, "api": true, "gateway": true, "broker": true,
	"redis": true, "postgres": true, "mysql": true, "kafka": true,
	"mongo": true, "mongodb": true, "rabbitmq": true, "nginx": true,
	"elasticsearch": true, "storefront": true, "scheduler": true}

// notNames are words that precede "service" without naming one.
var notNames = map[string]bool{"the": true, "a": true, "any": true,
	"which": true, "what": true, "my": true, "our": true, "this": true,
	"that": true, "each": true, "every": true, "no": true, "one": true,
	"other": true, "broken": true, "failing": true, "whole": true,
	"is": true, "are": true, "of": true, "in": true, "to": true,
	"and": true, "or": true, "some": true, "all": true, "same": true,
	"new": true, "old": true, "first": true, "last": true,
	"their": true, "his": true, "her": true, "its": true, "but": true,
	"with": true, "if": true, "when": true, "while": true, "because": true,
	"after": true, "before": true, "from": true, "for": true, "than": true,
	"so": true, "then": true, "not": true, "your": true, "about": true}

// unknownName is a word that reads like the name of a workload kwatch
// does not have: hyphenated, a part such as "database", or right before
// "service" or "deployment".
func unknownName(words []string, n askNames) string {
	for i, w := range words {
		if len(n.workloads[w]) > 0 || n.spaces[w] != "" {
			continue
		}
		hyphen := strings.Contains(strings.Trim(w, "-"), "-") &&
			strings.ContainsAny(w, "abcdefghijklmnopqrstuvwxyz")
		if hyphen && !plainHyphens[w] && !strings.HasPrefix(w, "non-") ||
			partWords[w] {
			return w
		}
		if i+1 < len(words) && nameAfter[words[i+1]] && !notNames[w] &&
			!commonWords[w] &&
			len(w) > 2 {
			return w
		}
	}
	return namedByPlace(strings.Join(words, " "), n)
}

// about reports whether p concerns the subject.
func (a askSubject) about(p incident.Incident) bool {
	if a.whole() {
		return true
	}
	ids := append([]inventory.EntityID{p.Root}, p.Merged...)
	ids = append(ids, p.Impact...)
	for _, f := range p.Members {
		ids = append(ids, f.Entity)
	}
	return slices.ContainsFunc(ids, func(id inventory.EntityID) bool {
		if a.name == "" {
			return id.Namespace == a.namespace ||
				(id.Kind == kube.KindNamespace && id.Name == a.namespace)
		}
		return a.is(id) || a.is(p.Belongs[id])
	})
}

func (a askSubject) is(id inventory.EntityID) bool {
	return id.Name == a.name &&
		(a.namespace == "" || id.Namespace == a.namespace)
}
