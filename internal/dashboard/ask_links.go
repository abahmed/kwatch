package dashboard

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
)

// maxLinksTold bounds the objects one answer names.
const maxLinksTold = 5

// Around a name, the verb's side tells who uses whom: "who uses NAME"
// asks for its users, "what does NAME use" for its own needs.
const useVerbs = `(?:us(?:es?|ing)|call(?:s|ing)?|depend(?:s|ing)?|` +
	`rel(?:y|ies|ying)|talk(?:s|ing)?|connect(?:s|ed|ing)?|needs?|` +
	`mounts?|consum(?:es?|ing)|hit(?:s|ting)?|ping(?:s|ing)?|` +
	`go(?:es)? through|(?:send(?:s|ing)?|mak(?:es?|ing)) ` +
	`(?:\w+ )?(?:requests?|traffic|calls?) to|reach(?:es|ing)?)`

var (
	usersBefore = question.Words(`\b` + useVerbs + `(?: (?:on|to))?` +
		`(?: the| our)?$|\b(?:dependents|users|callers|clients|consumers) ` +
		`(?:of|for)(?: the| our)?$`)
	needsAfter = question.Words(`^(?:s)?(?: service| deployment| pods?)? ` +
		`(?:is |are )?(?:` + useVerbs + `\b|dependencies\b)`)
	needsBefore = question.Words(`\bdependenc(?:y|ies) (?:of|for)` +
		`(?: the| our)?$`)
	// otherUse asks how much, or for one property, not for a link.
	otherUse = question.Words(`\b(?:how|why|when|much|most|image|` +
		`version|tag|port|node|namespace|restarts?|failing|broken|` +
		`error|wrong|share|rate|percent\w*)\b`)
)

// linkQuestion reads who uses the named object, or what it uses.
func (q asked) linkQuestion(spoken string) (users, needs bool) {
	name := strings.ToLower(q.subject.name)
	before, after, found := strings.Cut(" "+strings.ToLower(spoken)+" ",
		" "+name+" ")
	if name == "" || !found || q.namesFigure() ||
		otherUse.MatchString(before+" "+after) {
		return false, false
	}
	before, after = strings.TrimSpace(before), " "+strings.TrimSpace(after)
	return usersBefore.MatchString(before),
		needsBefore.MatchString(before) || needsAfter.MatchString(after)
}

// users names what is set to use the subject: the workloads that call
// it, and the routes and APIs that send it traffic.
func (q asked) users() string {
	model := q.s.sources.model.Load()
	if model == nil || q.subject.name == "" {
		return ""
	}
	m := *model
	targets, own := q.fronts(m)
	var found []inventory.EntityID
	for _, target := range targets {
		relations := []inventory.RelationType{inventory.Calls,
			inventory.RoutesTo, inventory.Serves}
		if target.Kind == kube.KindConfigMap {
			relations = []inventory.RelationType{inventory.References}
		}
		for _, relation := range relations {
			for _, id := range m.Related(target, relation,
				inventory.Incoming) {
				id = kube.TopOwner(m, id)
				if id.Kind != "endpointslice" && !own[id] &&
					!slices.Contains(found, id) {
					found = append(found, id)
				}
			}
		}
	}
	return namedObjects(found)
}

// fronts are the subject's own objects and the Services in front of its
// pods; own holds the same objects to tell others from them.
func (q asked) fronts(m inventory.Reader) (
	targets []inventory.EntityID, own map[inventory.EntityID]bool,
) {
	own = map[inventory.EntityID]bool{}
	add := func(id inventory.EntityID) {
		if !own[id] {
			own[id] = true
			targets = append(targets, id)
		}
	}
	for _, id := range q.subject.ids {
		add(id)
		for _, pod := range incident.PodsOf(m, id, nil) {
			add(pod)
			for _, by := range selecting(m, pod, kube.KindService) {
				add(by)
			}
		}
	}
	return targets, own
}

// selecting are the objects of one kind whose selector matches the pod.
// The inventory stores no such link: it is read from the selector.
func selecting(
	m inventory.Reader, pod inventory.EntityID, kind inventory.Kind,
) []inventory.EntityID {
	var found []inventory.EntityID
	for _, id := range m.EntitiesIn(kind, pod.Namespace) {
		if slices.ContainsFunc(kube.Links(m, id), func(l kube.Link) bool {
			return l.Type == inventory.Selects && l.To == pod
		}) {
			found = append(found, id)
		}
	}
	return found
}

// needs names what the subject's pods are set to use.
func (q asked) needs() string {
	model := q.s.sources.model.Load()
	if model == nil {
		return ""
	}
	m := *model
	groups := []struct {
		verb     string
		relation inventory.RelationType
		kinds    []inventory.Kind
		ids      []inventory.EntityID
	}{
		{"calls", inventory.Calls, nil, nil},
		{"reads", inventory.References, []inventory.Kind{
			kube.KindConfigMap, kube.KindSecret}, nil},
		{"mounts", inventory.Mounts, nil, nil},
	}
	_, own := q.fronts(m)
	for _, id := range q.subject.ids {
		for _, pod := range incident.PodsOf(m, id, nil) {
			for i := range groups {
				g := &groups[i]
				for _, to := range m.Related(pod, g.relation,
					inventory.Outgoing) {
					if (g.kinds == nil || slices.Contains(g.kinds, to.Kind)) &&
						!own[to] && to.Name != "kube-root-ca.crt" &&
						!slices.Contains(g.ids, to) {
						g.ids = append(g.ids, to)
					}
				}
			}
		}
	}
	var parts []string
	for _, g := range groups {
		if len(g.ids) > 0 {
			parts = append(parts, g.verb+" "+namedObjects(g.ids))
		}
	}
	return strings.Join(parts, "; ")
}

func namedObjects(ids []inventory.EntityID) string {
	slices.SortFunc(ids, compareEntities)
	var names []string
	for _, id := range ids[:min(len(ids), maxLinksTold)] {
		name := id.Name
		if id.Namespace != "" {
			name = id.Namespace + "/" + name
		}
		kind := string(id.Kind)
		if id.Kind == kube.KindExternalEndpoint {
			kind = "external"
		}
		names = append(names, kind+" "+name)
	}
	text := strings.Join(names, ", ")
	if more := len(ids) - maxLinksTold; more > 0 {
		text += " and " + plural(more, "more")
	}
	return text
}

// usersText says who uses the subject. Links come from settings alone,
// so an empty list is not proof that nobody does.
func (q asked) usersText() string {
	if found := q.users(); found != "" {
		return sentence(q.subject.label() + " is used by " + found)
	}
	return "No workload names " + q.subject.label() + " in the settings " +
		"kwatch can read. An address inside a ConfigMap is not one of them."
}

func (q asked) needsText() string {
	if found := q.needs(); found != "" {
		return sentence(q.subject.label() + " " + found)
	}
	text := "The settings kwatch can read name nothing that " +
		q.subject.label() + " uses."
	if q.holdsState() {
		text += " " + q.state()
	}
	return text
}
