package dashboard

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
)

type complaint struct {
	name string
	// asked finds the symptom in the question, told in a problem.
	asked, told *question.Pattern
}

// complaintOf are the symptoms by the topic the model tells.
var complaintOf = map[string]complaint{
	"image_pull": symptoms[2], "dns": symptoms[1], "connect": symptoms[10],
	"http_error": symptoms[11], "eviction": symptoms[12],
	"probe": symptoms[8], "permission": symptoms[13],
	"config_missing": {name: "a missing ConfigMap, Secret or variable",
		told: question.Words(`configmap|\bsecret|required env|` +
			`variable|must be set|createcontainerconfig`)},
}

// symptoms are what a question can complain of. An open problem that
// mentions the symptom is the answer; when none does, the answer says so
// before it tells what else is open.
var symptoms = []complaint{{"a full " +
	"disk", question.Words(`\b(?:disks?|storage|out of space|` +
	`no space)\b`), question.Words(`\bdisk|no space|ephemeral|` +
	`volume .*full`)},
	{"DNS", question.Words(`\bdns\b|\bresolv(?:e|es|ing|er)\b|` +
		`\bname resolution\b|\bno such host\b`),
		question.Words(`\bdns\b|no such host|resolv(?:e|ing) `)},
	{"an image pull", question.Words(`\bimage ?pull\w*|\bpull\w*\b.*\b` +
		`images?\b|\bimages?\b.*\bpull\w*\b|\bregistry\b`),
		question.Words(`image ?pull|pull .*image|image .*(?:pull|` +
			`does not exist|not found)|registry\b.*\b(?:refused|denied|` +
			`unauthorized|unreachable|timed out|failed)`)},
	{"running out of memory", question.Words(`\boom\w*|\bout of ` +
		`memory\b|\bmemory leak\w*|\bleak\w*\b`),
		question.Words(`\boom|out of memory|memory limit`)},
	{"a certificate", question.Words(`\b(?:certs?|certificates?|tls|` +
		`ssl|https|not secure)\b`),
		question.Words(`\bcert|\btls\b|x509`)},
	{"a secret", question.Words(`\b(?:secrets?|tokens?)\b`),
		question.Words(`\bsecret|\btoken`)},
	{"a volume", question.Words(`\b(?:pvcs?|volumes?)\b`),
		question.Words(`\bvolume|\bpvc|mount`)},
	{"a network policy", question.Words(`\bnetwork ?polic(?:y|ies)\b`),
		question.Words(`network ?polic`)},
	{"a probe", question.Words(`\b(?:liveness|readiness|startup|` +
		`probes?|health ?checks? (?:fail\w*|keeps?))\b`),
		question.Words(`probe|liveness|readiness`)},
	{"an autoscaler", question.Words(`\bauto ?scal\w+|\bhpas?\b`),
		question.Words(`autoscal|\bhpa\b`)},
	{"a refused or failed connection", question.Words(`\bconnect\w*\b|` +
		`\b(?:cant|can't|cannot|not) reach\b|\bunreachable\b|\btime ?outs?\b|` +
		`\btimed out\b`), question.Words(`connect|unreachable|` +
		`time ?out|timed out|can't reach`)},
	{"an HTTP error", question.Words(`\b(?:[45]\d\d|[45]xx)s?\b`),
		question.Words(`\b(?:http|status|code|returns?|answers?)\b` +
			`[^.\n]{0,12}\b[45]\d\d\b|\b[45]\d\d (?:errors?|` +
			`responses?)\b|\b[45]xx\b`)},
	{"an eviction", question.Words(`\bevict\w*\b`),
		question.Words(`\bevict`)},
	{"a refused permission", question.Words(`\b(?:permission|` +
		`permissions|forbidden|denied|rbac)\b`),
		question.Words(`permission|forbidden|denied|not allowed`)},
	{"a lease", question.Words(`\blease\b|\bleader\b`),
		question.Words(`\blease|\bleader`)},
}

// aboutSymptom answers a complaint with the open problems that mention it,
// or says first that none does.
func (q asked) aboutSymptom(out *AskResponse) bool {
	if !out.Sure || len(out.facts) != 1 ||
		out.facts[0] != "problems" {
		return false
	}
	said := strings.ToLower(out.Answer)
	for _, s := range symptoms {
		if !s.asked.MatchString(q.text) {
			continue
		}
		if s.told.MatchString(said) || s.asked.MatchString(said) {
			return true
		}
		open := q.open()
		var about []incident.Incident
		for _, p := range open {
			if s.told.MatchString(q.wordsOf(p)) {
				about = append(about, p)
			}
		}
		switch {
		case len(about) == 1:
			out.Answer = q.describe(about[0])
		case len(about) > 1:
			out.Answer = q.listOpen(about)
		default:
			none := "No open problem mentions " + s.name + "."
			if q.subject.name != "" {
				none = "No open problem of " + q.subject.label() +
					" mentions " + s.name + "."
			}
			out.Answer = none + " " + out.Answer
			return true
		}
		out.Links = []AskLink{}
		q.link(out, about)
		return true
	}
	return false
}

// wordsOf is all that kwatch says of a problem, in lower case.
func (q asked) wordsOf(p incident.Incident) string {
	parts := []string{titleFor(p, q.s.texts.redact), q.capturedLine(p)}
	for _, l := range p.Said.Lines {
		parts = append(parts, l.Text)
	}
	for _, f := range p.Members {
		parts = append(parts, string(f.Reason))
	}
	return strings.ToLower(strings.Join(parts, "\n"))
}

// ordered tells the open problems by the time they began, for a timeline
// or the first failure.
func (q asked) ordered(inventory.Reader) string {
	list := slices.Clone(q.open())
	if len(list) < 2 {
		return ""
	}
	slices.SortStableFunc(list, func(a, b incident.Incident) int {
		return began(a).Compare(began(b))
	})
	return "In the order kwatch saw them: " + q.list(list)
}

func (q asked) plainWords(inventory.Reader) string {
	list := q.open()
	if len(list) == 0 {
		return ""
	}
	var names []string
	for _, p := range list {
		what, _, _ := strings.Cut(titleFor(p, q.s.texts.redact), ": ")
		name := strings.TrimSuffix(what, ".") + " since " + q.when(began(p))
		if p.Root.Name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "In plain words: " +
		strings.ReplaceAll(listed(names), ";", ",") +
		". kwatch sees no other open problem in " + q.subject.label()
}

// killed names the containers whose last run ran out of memory.
func (q asked) killed(m inventory.Reader) string {
	var names []string
	for _, e := range q.within(m, kube.KindContainer) {
		if text(e, kube.AttrLastReason) != reasons.OOMKilled {
			continue
		}
		name := spaced(e.ID)
		if at := timeOf(e, kube.AttrLastFinished); !at.IsZero() {
			name += " (" + q.when(at) + ")"
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return "No container's last run was killed for running out of memory"
	}
	slices.Sort(names)
	return "Last run killed for running out of memory: " +
		strings.ReplaceAll(listed(names), ";", ",")
}

func (q asked) nodesNow(m inventory.Reader) string {
	nodes := q.nodes(m)
	if len(nodes) == 0 {
		return ""
	}
	return nodesCondition(nodes)
}

func (q asked) restarts(m inventory.Reader) string {
	if q.subject.name != "" {
		return ""
	}
	return strings.TrimSuffix(q.mostRestarts(m), ".") + ". kwatch counts " +
		"them since each pod was created, not per day"
}

func began(p incident.Incident) time.Time {
	if at := p.Onset(); !at.IsZero() {
		return at
	}
	return p.Opened
}
