package incident

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A problem title leads with one object, its subject: the failing pod,
// the workload it runs, the cause. When that object stops failing in
// the incident while other members still fail (it recovered, moved or
// was deleted), the title is about something the incident no longer
// is, and it is written again, once. Recoveries of other members keep
// the title (noteProblem).

// SetProblemAbout is SetProblem for a title the composer wrote about
// subject. The subject is kept only when it is part of the incident
// now (inStory): one the incident cannot place is never checked, so a
// title is never written again and again. No-op for an unknown
// incident or an empty title.
func (m *Manager) SetProblemAbout(
	id, title, full string, subject inventory.EntityID,
) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.incidents[id]
	if p == nil || title == "" {
		return
	}
	p.Problem, p.ProblemFull = title, full
	p.titleSubject = inventory.EntityID{}
	if inStory(p, subject) {
		p.titleSubject = subject
	}
	p.Pending.subjectChecked = true
}

// subjectLeft reports a title whose subject is no longer part of p,
// once: the subject is forgotten when it reports one, and a title
// restored without a subject is checked by its words (legacyTitleLeft)
// the first time only. Inside the restore grace a saved member that is
// not back yet still counts (expectedBack): a subject or a name it
// leaves open is judged again when the grace ends (subjectAfterGrace).
func subjectLeft(p *Incident, grace bool) bool {
	p.Pending.subjectDeferred = false
	if p.Problem == "" {
		return false
	}
	if !p.Pending.subjectChecked && p.titleSubject.IsZero() {
		return legacyLeft(p, grace)
	}
	p.Pending.subjectChecked = true
	if p.titleSubject.IsZero() || inStory(p, p.titleSubject) {
		return false
	}
	if grace && expectedBack(p, p.titleSubject) {
		p.Pending.subjectDeferred = true
		return false
	}
	p.titleSubject = inventory.EntityID{}
	return true
}

// legacyLeft is the one check of a title restored without a subject.
// Inside the restore grace only a title naming an object that left
// uses it up: any other is checked again when the grace ends, as a
// saved member it names may never come back.
func legacyLeft(p *Incident, grace bool) bool {
	left := legacyTitleLeft(p, grace)
	if grace && !left {
		p.Pending.subjectDeferred = true
		return false
	}
	p.Pending.subjectChecked = true
	return left
}

// inStory reports whether id is part of what p is about now: its root,
// its cause and the chain to its failures, a merged outage, a failing
// member (a container's pod with it) or what those members affect.
func inStory(p *Incident, id inventory.EntityID) bool {
	if id.IsZero() || id == p.Root || slices.Contains(p.Merged, id) ||
		slices.Contains(p.Impact, id) {
		return true
	}
	if p.Cause != nil && (id == p.Cause.Root ||
		slices.Contains(p.Cause.Chain, id)) {
		return true
	}
	for key, f := range p.Members {
		if !f.Advisory && (key.Entity == id || podOfContainer(
			key.Entity) == id) {
			return true
		}
	}
	return false
}

// podOfContainer is the pod of a container ("pod/container"), else
// the zero ID.
func podOfContainer(id inventory.EntityID) inventory.EntityID {
	pod, _, ok := strings.Cut(id.Name, "/")
	if id.Kind != kube.KindContainer || !ok {
		return inventory.EntityID{}
	}
	return inventory.CoreID(kube.KindPod, id.Namespace, pod)
}

// legacyTitleLeft reports a title, restored from a record saved before
// its subject was kept, that names an object the incident knew (its
// timeline, its first message, the members the title was saved for)
// and that is no longer part of it. Only names no current object of
// the incident shares count, so a title naming what still fails stays.
// Inside the restore grace a saved member not back yet counts as one.
func legacyTitleLeft(p *Incident, grace bool) bool {
	title := p.FullTitle()
	for _, id := range knownObjects(p) {
		if id.Kind == kube.KindNamespace || inStory(p, id) ||
			sharesName(p, id.Name) ||
			grace && expectedName(p, nameOf(id)) {
			continue
		}
		if namesObject(title, nameOf(id)) {
			return true
		}
	}
	return false
}

// knownObjects are the objects p's record remembers: the members its
// timeline and its title were about, and its first message's subject.
func knownObjects(p *Incident) []inventory.EntityID {
	var out []inventory.EntityID
	for _, e := range p.Timeline {
		if e.Entity != nil {
			out = append(out, *e.Entity)
		}
	}
	if was := p.Pending.titledFor; was != nil {
		for key := range was.members {
			out = append(out, key.Entity)
		}
	}
	return append(out, p.Subject)
}

// sharesName reports an object of p's story named name, which the
// title may name instead.
func sharesName(p *Incident, name string) bool {
	ids := append([]inventory.EntityID{p.Root}, p.Impact...)
	ids = append(ids, p.Merged...)
	if p.Cause != nil {
		ids = append(ids, p.Cause.Root)
		ids = append(ids, p.Cause.Chain...)
	}
	for key, f := range p.Members {
		if !f.Advisory {
			ids = append(ids, key.Entity, podOfContainer(key.Entity))
		}
	}
	for _, id := range ids {
		if name != "" && nameOf(id) == name {
			return true
		}
	}
	return false
}

// nameOf is how a title names id: a container by its pod.
func nameOf(id inventory.EntityID) string {
	if pod := podOfContainer(id); !pod.IsZero() {
		return pod.Name
	}
	return id.Name
}

// namesObject reports name as a whole word of title: not part of a
// longer name ("api" is not named by "api-1").
func namesObject(title, name string) bool {
	if name == "" {
		return false
	}
	for from := 0; ; {
		i := strings.Index(title[from:], name)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(name)
		if !nameByte(title, start-1) && !nameEndsAt(title, end) {
			return true
		}
		from = start + 1
	}
}

// nameEndsAt reports a name character at i of title; a dot counts only
// when a name character follows it, so a name ending a sentence ends.
func nameEndsAt(title string, i int) bool {
	if i < len(title) && title[i] == '.' {
		return nameByte(title, i+1)
	}
	return nameByte(title, i)
}

// nameByte reports a character of an object name at i of title.
func nameByte(title string, i int) bool {
	if i < 0 || i >= len(title) {
		return false
	}
	c := title[i]
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
		c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.'
}
