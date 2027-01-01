package dashboard

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
)

// clusterOther are questions that ask for more than what exists.
var clusterOther = question.Words(`\b(?:why|chang\w*|new|fix\w*|` +
	`affected|depends?|broken?|fail\w*|crash\w*|delet\w*|remov\w*|` +
	`how (?:do|can|to)|renew\w*|rotate\w*|create\w*|resize\w*|expand\w*)\b`)

// clusterFacts are questions about the whole cluster or a namespace,
// each with the fact that answers it. An empty answer passes.
var clusterFacts = []struct {
	words *question.Pattern
	tell  func(asked, inventory.Reader) string
}{
	{question.Words(`\b(?:what|which) it version\b|\bversion of it\b|` +
		`\bit version\b.*\bcluster\b|\b(?:cluster|k8s|kubernetes|api ` +
		`?server|server)` +
		`(?:'s)? version\b|\bversion (?:of|is) (?:the |our |this )?` +
		`(?:cluster|k8s|kubernetes|api ?server)\b`), asked.clusterVersion},
	{certWords, asked.certsEnding},
	{question.Words(`\b(?:volumes?|pvcs?)\b.*\b(?:full\w*|space|` +
		`usage|used?|size|left)\b|\b(?:full\w*|space|usage) .*\b(?:volumes?|` +
		`pvcs?)\b`), asked.volumesFull},
	{question.Words(`\bmost (?:restarts|restarted)\b|` +
		`\brestart(?:s|ed|ing)? (?:the )?most\b|\btop restarts\b`),
		asked.mostRestarts},
	{withoutWords, asked.without},
	{question.Words(`\b(?:suspended|paused) cron ?jobs?\b|` +
		`\bcron ?jobs?\b.*\b(?:suspended|paused|on hold)\b`),
		asked.suspendedJobs},
	{question.Words(`\bcount(?:s|ed)? (?:of )?pods?\b|\bpods? (?:count|` +
		`total)\b`), asked.podsCounted},
}

// countedKinds are the objects a question can count or list.
var countedKinds = []struct {
	words string
	kind  inventory.Kind
	one   string
	// names is false where only the count is told.
	names bool
}{
	{`namespaces?`, kube.KindNamespace, "namespace", true},
	{`deployments?`, kube.KindDeployment, "deployment", true},
	{`stateful ?sets?`, kube.KindStatefulSet, "statefulset", true},
	{`daemon ?sets?`, kube.KindDaemonSet, "daemonset", true},
	{`cron ?jobs?`, kube.KindCronJob, "cronjob", true},
	{`jobs?`, kube.KindJob, "job", true},
	{`services?|svcs?`, kube.KindService, "service", true},
	{`ingress(?:es)?`, kube.KindIngress, "ingress", true},
	{`pvcs?|volume claims?|volumes?`, kube.KindPVC, "volume claim", true},
	{`hpas?|autoscalers?`, kube.KindHPA, "autoscaler", true},
	{`secrets?`, kube.KindSecret, "secret", false},
	{`config ?maps?`, kube.KindConfigMap, "configmap", false},
	{`containers?`, kube.KindContainer, "container", false},
}

const (
	askWhat = `^(?:please |can you |could you |hey |so )*(?:how many|` +
		`(?:the )?(?:number|count|list) of|count|list|show(?: me)?|give me|` +
		`what|which)(?: (?:all|the|my|our|are|is|different|total|of)){0,3} `
	askWhere = `(?: (?:do|does|are|is|we|i|you|have|has|there|in|it|` +
		`running|exist|the|this|our|my|cluster|namespace|now|currently|` +
		`here|got|right|total|see|please)){0,8}[?.! ]*$`
)

var podsAsked = question.Words(askWhat + `pods?` + askWhere)

// aboutCluster answers a question about what the cluster or a namespace
// holds; it reports whether it did.
func (q asked) aboutCluster(out *AskResponse) bool {
	model := q.s.sources.model.Load()
	// "kubernetes" is also the name of the API server's Service.
	if model == nil || q.subject.name != "" &&
		q.subject.name != "kubernetes" ||
		clusterOther.MatchString(q.text) ||
		runningWords.MatchString(q.text) {
		return false
	}
	answer := ""
	for _, fact := range clusterFacts {
		if fact.words.MatchString(q.text) {
			answer = fact.tell(q, *model)
			break
		}
	}
	if answer == "" && podsAsked.MatchString(q.text) {
		answer = q.podsCounted(*model)
	}
	if answer == "" {
		answer = q.kindCounted(*model)
	}
	if answer == "" {
		return false
	}
	out.Kind, out.Answer = "state", answer
	if strings.Contains(answer, "how full the volumes") {
		out.Kind = "metrics"
	}
	out.facts = []string{out.Kind}
	if strings.HasPrefix(answer, restartsHead) {
		out.alike = "problems"
	}
	return true
}

// within are the objects of a kind in the namespace asked about.
func (q asked) within(
	m inventory.Reader, kind inventory.Kind,
) []inventory.Entity {
	var out []inventory.Entity
	for _, id := range m.Entities(kind) {
		if q.subject.namespace != "" && id.Namespace != q.subject.namespace {
			continue
		}
		if e, ok := m.Entity(id); ok {
			out = append(out, e)
		}
	}
	return out
}

func (q asked) kindCounted(m inventory.Reader) string {
	for _, k := range countedKinds {
		if !question.Words(askWhat + `(?:` + k.words + `)` +
			askWhere).MatchString(q.text) {
			continue
		}
		if k.kind == kube.KindNamespace && q.subject.namespace != "" {
			return ""
		}
		var names []string
		all := q.within(m, k.kind)
		for _, e := range all {
			names = append(names, spaced(e.ID))
		}
		if len(all) == 0 {
			// Not every kind is read in every cluster: no claim of none.
			return "kwatch sees no " + k.one + " in " + q.subject.label() + "."
		}
		text := counted(len(all), k.one)
		if k.kind == kube.KindIngress && len(all) > 1 {
			text = plural(len(all), "ingresses")
		}
		text += " in " + q.subject.label()
		if k.names {
			slices.Sort(names)
			text += ": " + strings.Join(names[:min(len(names),
				maxRunningTold)], ", ")
			if more := len(names) - maxRunningTold; more > 0 {
				text += fmt.Sprintf(" and %d more", more)
			}
		}
		return text + "."
	}
	return ""
}

func spaced(id inventory.EntityID) string {
	if id.Namespace == "" {
		return id.Name
	}
	return id.Namespace + "/" + id.Name
}

// podsCounted counts the pods by phase, the running first.
func (q asked) podsCounted(m inventory.Reader) string {
	count := map[string]int{}
	pods := q.within(m, kube.KindPod)
	for _, e := range pods {
		count[strings.ToLower(text(e, kube.AttrPhase))]++
	}
	if len(pods) == 0 {
		return "kwatch sees no pod in " + q.subject.label() + "."
	}
	var parts []string
	for _, phase := range []string{"running", "pending", "failed",
		"succeeded", "unknown"} {
		if n := count[phase]; n > 0 {
			parts = append(parts, plural(n, phase))
		}
	}
	answer := counted(len(pods), "pod") + " in " + q.subject.label()
	if len(parts) > 0 {
		answer += ": " + strings.Join(parts, ", ")
	}
	if n := q.podsNotReady(m); n > 0 {
		// A pod that crashes over and over still has the phase Running.
		answer += ". Of the running, " + fmt.Sprint(n) +
			" with a container not ready"
	}
	return answer + "."
}

// podsNotReady counts the running pods with a container not ready.
func (q asked) podsNotReady(m inventory.Reader) int {
	n := 0
	for _, e := range q.within(m, kube.KindPod) {
		if text(e, kube.AttrPhase) != "Running" {
			continue
		}
		for _, id := range containerIDs(m, e.ID) {
			c, _ := m.Entity(id)
			if a, ok := c.Attribute(kube.AttrReady); ok {
				if ready, _ := a.Value.AsBool(); !ready {
					n++
					break
				}
			}
		}
	}
	return n
}

func (q asked) clusterVersion(m inventory.Reader) string {
	e, _ := m.Entity(kube.APIServer)
	version := text(e, kube.AttrServerVersion)
	if version == "" {
		return "kwatch has not read the version of the cluster."
	}
	return "The cluster runs Kubernetes " + version + "."
}

// certsEnding are the certificates of the cluster that end first.
func (q asked) certsEnding(m inventory.Reader) string {
	var certs []inventory.Entity
	for _, e := range q.within(m, kube.KindSecret) {
		if !timeOf(e, kube.AttrCertExpiry).IsZero() {
			certs = append(certs, e)
		}
	}
	if len(certs) == 0 {
		return "kwatch sees no certificate in " + q.subject.label() + "."
	}
	slices.SortFunc(certs, func(a, b inventory.Entity) int {
		return cmp.Or(timeOf(a, kube.AttrCertExpiry).Compare(
			timeOf(b, kube.AttrCertExpiry)), compareEntities(a.ID, b.ID))
	})
	var rows []string
	for _, e := range certs {
		ends, verb := timeOf(e, kube.AttrCertExpiry), " ends on "
		if ends.Before(q.now) {
			verb = " ended on "
		}
		rows = append(rows, spaced(e.ID)+verb+
			ends.In(q.zone).Format("2 Jan 2006"))
	}
	return "Certificates, first to end: " + listed(rows) + "."
}

func (q asked) volumesFull(m inventory.Reader) string {
	return q.highest(m, kube.KindPVC, kube.AttrVolumeUsedPct,
		"Volumes, fullest first: ", "%s %.0f%% full",
		"kwatch has no reading of how full the volumes are.")
}

const restartsHead = "Most restarts: "

func (q asked) mostRestarts(m inventory.Reader) string {
	return q.highest(m, kube.KindContainer, kube.AttrRestarts,
		restartsHead, "%s %.0f",
		"kwatch sees no container that restarted.")
}

// highest lists the objects of a kind with the highest value of attr.
func (q asked) highest(
	m inventory.Reader, kind inventory.Kind, attr, head, row, none string,
) string {
	var found []inventory.Entity
	for _, e := range q.within(m, kind) {
		if number(e, attr) > 0 {
			found = append(found, e)
		}
	}
	if len(found) == 0 {
		return none
	}
	slices.SortFunc(found, func(a, b inventory.Entity) int {
		return cmp.Or(cmp.Compare(number(b, attr), number(a, attr)),
			compareEntities(a.ID, b.ID))
	})
	var rows []string
	for _, e := range found {
		rows = append(rows, fmt.Sprintf(row, spaced(e.ID), number(e, attr)))
	}
	return head + listed(rows) + "."
}

func (q asked) suspendedJobs(m inventory.Reader) string {
	var names []string
	for _, e := range q.within(m, kube.KindCronJob) {
		if flag(e, kube.AttrSuspended) {
			names = append(names, spaced(e.ID))
		}
	}
	if len(names) == 0 {
		return "No cronjob is suspended in " + q.subject.label() + "."
	}
	slices.Sort(names)
	return "Suspended: " + listed(names) + "."
}
