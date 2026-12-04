package kube

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// schedulerMessage matches "0/20 nodes are available: 12 Insufficient
// memory, 3 node(s) had untolerated taint {...}."
var (
	schedulerTotal  = regexp.MustCompile(`0/(\d+) nodes are available`)
	schedulerReason = regexp.MustCompile(`^(\d+) (.+)$`)
)

// Blocker is one reason the scheduler rejected nodes.
type Blocker struct {
	Reason string
	Nodes  int
}

// selectorReason is the scheduler's name for the pod's own node selector
// or affinity rejecting a node.
const selectorReason = "node affinity/selector"

// IsSelectorReason reports the scheduler's reason for nodes the pod's
// own node selector or affinity rejects.
func IsSelectorReason(reason string) bool {
	return strings.Contains(reason, selectorReason)
}

// ParseSchedulerMessage decodes a FailedScheduling message into blockers,
// most common first, and the node count. Nodes the pod's own selector
// excludes are excluded on purpose, so that reason ranks after every
// other reason: it names the cause only when nothing else rejects.
func ParseSchedulerMessage(message string) ([]Blocker, int) {
	head, tail, found := strings.Cut(message, ":")
	if !found {
		return nil, 0
	}
	// The scheduler appends its preemption verdict, which repeats the node
	// count ("preemption: 0/5 nodes are available: 5 Preemption is not
	// helpful ..."); those are not scheduling blockers.
	if i := strings.Index(strings.ToLower(tail), "preemption:"); i >= 0 {
		tail = tail[:i]
	}
	total := 0
	if m := schedulerTotal.FindStringSubmatch(head); m != nil {
		total, _ = strconv.Atoi(m[1])
	}
	// Items are separated by ", ". Dots belong to the item (extended
	// resources such as nvidia.com/gpu, taint keys); only the one that
	// ends the message is dropped.
	tail = strings.TrimSuffix(strings.TrimSpace(tail), ".")
	var blockers []Blocker
	for _, part := range strings.Split(tail, ", ") {
		m := schedulerReason.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil {
			continue
		}
		nodes, _ := strconv.Atoi(m[1])
		reason := strings.TrimSpace(strings.TrimPrefix(m[2], "node(s) "))
		if i := strings.Index(reason, " {"); i > 0 {
			reason = reason[:i]
		}
		// Newer schedulers add a sentence to the item ("[NodeAffinity].
		// no new claims to deallocate,"): it is not the reason.
		reason, _, _ = strings.Cut(reason, ". ")
		reason = strings.TrimRight(reason, ", ")
		blockers = append(blockers, Blocker{Reason: reason, Nodes: nodes})
	}
	sort.SliceStable(blockers, func(i, j int) bool {
		a, b := blockers[i], blockers[j]
		if sel := IsSelectorReason(a.Reason); sel !=
			IsSelectorReason(b.Reason) {
			return !sel
		}
		return a.Nodes > b.Nodes
	})
	return blockers, total
}
