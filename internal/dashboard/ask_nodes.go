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

// maxNodesTold bounds the nodes one answer lists.
const maxNodesTold = 5

var (
	nodeWords = question.Words(`\b(?:nodes?|machines?)\b`)
	// nodeOther are questions about nodes that ask for something else:
	// orders, releases, causes and what a lost node would break.
	nodeOther = question.Words(`\b(?:why|drain\w*|cordon|uncordon|` +
		`patch\w*|reboot\w*|restart\w*|upgrade\w*|add|added|new|joined|` +
		`removed|changed|happens?|breaks?|lose|lost|dies|goes|affected|` +
		`fix\w*|how (?:do|can|to))\b`)
	// nodeRoom asks how full the nodes are, whatever else is named.
	nodeRoom = question.Words(`\b(?:room|space|capacity) (?:left )?on ` +
		`(?:the |our |my )?(?:nodes?|machines?)\b|\b(?:nodes?|machines?) ` +
		`(?:is|are) (?:the )?(?:most|least) (?:loaded|busy|full)\b|` +
		`\b(?:nodes?|machines?)\b.*\b(?:take|fit|hold) more pods\b|` +
		`\bhow (?:ful+|busy|loaded) (?:are|is) (?:the |our |my )?(?:nodes?|` +
		`machines?)\b|\b(?:are|is) (?:any |the |our |my )*(?:nodes?|` +
		`machines?)\b.*\b(?:over ?load\w*|busy|full|loaded)\b`)
	nodeCount    = question.Words(`\bhow many\b|\bnumber of\b|\bcount\b`)
	nodePressure = question.Words(`\b(?:pressure|load\w*|over\w+|` +
		`busy|busiest|full\w*|hot|hottest|stress\w*|strain\w*|heav\w+|` +
		`struggling|low on|short of|most|highest|top|capacity|room|space)\b`)
	nodeUse = question.Words(`\b(?:usage|use|used|using|utili\w+|` +
		`metrics?|resources?|consum\w+)\b`)
	nodeState = question.Words(`\b(?:ready|notready|down|up|health\w*|` +
		`status|state|ok|okay|list|show|all|names?|cordoned|broken|` +
		`what|which|are|is)\b`)
)

// nodeUsage is one node: what its running pods use of what it can give.
type nodeUsage struct {
	name                        string
	ready, cordoned             bool
	pressure                    []string
	memory, memoryRoom          int64
	cpu, cpuRoom                int64
	pods                        int
	memoryMeasured, cpuMeasured bool
}

// aboutNodes answers a question about the nodes themselves; it reports
// whether it did. A question about a workload is never one.
func (q asked) aboutNodes(out *AskResponse) bool {
	model := q.s.sources.model.Load()
	room := nodeRoom.MatchString(q.text)
	if model == nil || !room &&
		(!q.ofNodes() || nodeOther.MatchString(q.text)) {
		return false
	}
	nodes := q.nodes(*model)
	var named []nodeUsage
	for _, n := range nodes {
		if n.name == q.subject.name {
			named = append(named, n)
		}
	}
	if !nodeWords.MatchString(q.text) && len(named) == 0 {
		return false
	}
	if len(nodes) == 0 {
		kind := "state"
		switch {
		case room:
			kind = "metrics"
		case !nodeCount.MatchString(q.text):
			return false
		}
		out.Kind, out.facts = kind, []string{kind}
		out.Answer = "kwatch sees no node in the cluster."
		return true
	}
	kind := q.nodesReply(nodes, named, out)
	if kind == "" {
		return false
	}
	out.Kind, out.facts = kind, []string{kind}
	return true
}

// nodesReply writes the answer about the nodes and returns its kind, or
// nothing when the question asks for none of it.
func (q asked) nodesReply(nodes, named []nodeUsage, out *AskResponse) string {
	want := use{memory: memoryWords.MatchString(q.text),
		cpu: cpuWords.MatchString(q.text)}
	measured := want.memory || want.cpu || nodeUse.MatchString(q.text)
	if !want.memory && !want.cpu {
		want = use{memory: true, cpu: true}
	}
	pressed := nodePressure.MatchString(q.text)
	switch {
	case nodeCount.MatchString(q.text) && !pressed:
		out.Answer = nodesCounted(nodes)
		return "state"
	case len(named) > 0 && (measured || pressed):
		out.Answer = nodesUse(named, want)
		return "metrics"
	case len(named) > 0:
		out.alike, out.Answer = "problems", nodesCondition(named)
		return "state"
	case pressed:
		out.Answer = underPressure(nodes, want)
		return "metrics"
	case measured:
		out.Answer = nodesUse(nodes, want)
		return "metrics"
	case nodeState.MatchString(q.text), len(strings.Fields(q.text)) < 3:
		out.alike, out.Answer = "problems", nodesCondition(nodes)
		return "state"
	}
	return ""
}

// ofNodes reports a question that names no object, or a node.
func (q asked) ofNodes() bool {
	for _, id := range q.subject.ids {
		if id.Kind != kube.KindNode {
			return false
		}
	}
	return q.subject.name == "" || len(q.subject.ids) > 0
}

func (q asked) nodes(m inventory.Reader) []nodeUsage {
	var out []nodeUsage
	for _, id := range m.Entities(kube.KindNode) {
		e, ok := m.Entity(id)
		if !ok {
			continue
		}
		n := nodeUsage{name: id.Name, cordoned: flag(e, kube.AttrUnschedulable),
			ready:      text(e, kube.ConditionKey("Ready")) == "True",
			memoryRoom: int64(number(e, kube.AttrMemoryAllocatable)),
			cpuRoom:    int64(number(e, kube.AttrCPUAllocatable))}
		for _, c := range []struct{ condition, word string }{
			{"MemoryPressure", "memory"}, {"DiskPressure", "disk"},
			{"PIDPressure", "process count"}} {
			if text(e, kube.ConditionKey(c.condition)) == "True" {
				n.pressure = append(n.pressure, c.word)
			}
		}
		for _, pod := range m.Related(id, inventory.RunsOn,
			inventory.Incoming) {
			n.pods++
			for _, c := range m.Related(pod, inventory.PartOf,
				inventory.Incoming) {
				if c.Kind == kube.KindContainer {
					n.read(m, c)
				}
			}
		}
		out = append(out, n)
	}
	return out
}

// read adds the last reading of one container.
func (n *nodeUsage) read(m inventory.Reader, id inventory.EntityID) {
	c, ok := m.Entity(id)
	if !ok {
		return
	}
	if _, ok := c.Attribute(kube.AttrMemoryWorking); ok {
		n.memory += int64(number(c, kube.AttrMemoryWorking))
		n.memoryMeasured = true
	}
	if _, ok := c.Attribute(kube.AttrCPUUsageMilli); ok {
		n.cpu += int64(number(c, kube.AttrCPUUsageMilli))
		n.cpuMeasured = true
	}
}

func nodesCounted(nodes []nodeUsage) string {
	ready, cordoned := 0, 0
	for _, n := range nodes {
		if n.ready {
			ready++
		}
		if n.cordoned {
			cordoned++
		}
	}
	text := "The cluster has " + counted(len(nodes), "node") + ", " +
		fmt.Sprint(ready) + " ready"
	if cordoned > 0 {
		text += ", " + fmt.Sprint(cordoned) + " closed to new pods"
	}
	return text + "."
}

// nodesCondition tells the nodes that are not well, or that all are.
func nodesCondition(nodes []nodeUsage) string {
	var ill []string
	for _, n := range nodes {
		var parts []string
		if !n.ready {
			parts = append(parts, "not ready")
		}
		if len(n.pressure) > 0 {
			parts = append(parts, "short of "+strings.Join(n.pressure, " and "))
		}
		if n.cordoned {
			parts = append(parts, "closed to new pods")
		}
		if len(parts) > 0 {
			ill = append(ill, "node "+n.name+" is "+strings.Join(parts, ", "))
		}
	}
	if len(ill) > 0 {
		return listed(ill) + "."
	}
	if len(nodes) == 1 {
		return "Node " + nodes[0].name + " is ready, with " +
			counted(nodes[0].pods, "pod") + "."
	}
	var names []string
	for _, n := range nodes {
		names = append(names, n.name)
	}
	return "All " + fmt.Sprint(len(nodes)) + " nodes are ready: " +
		listed(names) + "."
}

// underPressure tells the nodes that report pressure, else that none
// does and the fullest one.
func underPressure(nodes []nodeUsage, want use) string {
	var short []string
	for _, n := range nodes {
		if len(n.pressure) > 0 {
			short = append(short, "node "+n.name+" is short of "+
				strings.Join(n.pressure, " and "))
		}
	}
	if len(short) > 0 {
		return listed(short) + "."
	}
	text := "No node reports pressure."
	byFullness(nodes, want)
	if used := nodes[0].use(want); used != "" {
		text += " The fullest is " + nodes[0].name + ": " + used + "."
	}
	return text
}

func nodesUse(nodes []nodeUsage, want use) string {
	byFullness(nodes, want)
	var rows []string
	for _, n := range nodes {
		if used := n.use(want); used != "" {
			rows = append(rows, n.name+": "+used)
		}
	}
	if len(rows) == 0 {
		return "kwatch has no reading of the pods on the nodes now."
	}
	return "Used by pods on " + listed(rows) + "."
}

// use is "memory 5.1 GiB of 8.0 GiB (63%), CPU 1200m of 4000m (30%)".
func (n nodeUsage) use(want use) string {
	var parts []string
	if want.memory && n.memoryMeasured {
		parts = append(parts, "memory "+ofRoom(n.memory, n.memoryRoom,
			memoryAmount))
	}
	if want.cpu && n.cpuMeasured {
		parts = append(parts, "CPU "+ofRoom(n.cpu, n.cpuRoom, cpuAmount))
	}
	return strings.Join(parts, ", ")
}

func ofRoom(used, room int64, word func(int64) string) string {
	if room <= 0 {
		return word(used)
	}
	return fmt.Sprintf("%s of %s (%d%%)", word(used), word(room),
		used*100/room)
}

// byFullness puts the node with the highest share in use first.
func byFullness(nodes []nodeUsage, want use) {
	share := func(n nodeUsage) float64 {
		most := 0.0
		if want.memory && n.memoryRoom > 0 {
			most = float64(n.memory) / float64(n.memoryRoom)
		}
		if want.cpu && n.cpuRoom > 0 {
			most = max(most, float64(n.cpu)/float64(n.cpuRoom))
		}
		return most
	}
	slices.SortStableFunc(nodes, func(a, b nodeUsage) int {
		return cmp.Or(cmp.Compare(share(b), share(a)),
			cmp.Compare(a.name, b.name))
	})
}

// listed joins the first rows and counts the rest.
func listed(rows []string) string {
	text := strings.Join(rows[:min(len(rows), maxNodesTold)], "; ")
	if more := len(rows) - maxNodesTold; more > 0 {
		text += "; and " + fmt.Sprint(more) + " more"
	}
	return text
}

// counted is "1 pod" or "4 pods".
func counted(n int, one string) string {
	if n != 1 {
		one += "s"
	}
	return fmt.Sprint(n) + " " + one
}
