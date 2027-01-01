package compose

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// weightYoungNode ranks the node-age fact with the other placement facts.
const weightYoungNode = 0.35

// youngNodeSentences say that the failing pods began failing minutes
// after their node joined: "The failing pods run on node n3, which
// joined 2 minutes before they began failing.", or "Some of the
// failing pods run on node n3, ..." when pods on older nodes fail too.
// Pods on a node that just joined can fail while its network or DNS is
// still being set up; the fact is said, not concluded from.
func youngNodeSentences(f caseFacts) []sentence {
	minutes := map[string]int{}
	for _, m := range f.members {
		node, after, ok := youngNodeOf(m)
		if !ok {
			continue
		}
		if seen, known := minutes[node]; !known || after < seen {
			minutes[node] = after
		}
	}
	if len(minutes) == 0 {
		return nil
	}
	nodes := make([]string, 0, len(minutes))
	least := -1
	for node, after := range minutes {
		nodes = append(nodes, node)
		if least < 0 || after < least {
			least = after
		}
	}
	sort.Strings(nodes)
	which := "node " + nodes[0] + ", which"
	if len(nodes) > 1 {
		which = "nodes " + joinAnd(nodes, 3) + ", which"
	}
	return []sentence{proof(weightYoungNode, youngPodsSubject(f.members)+
		" on "+which+" joined "+
		minutesWords(time.Duration(least)*time.Minute)+
		" before they began failing.")}
}

// youngPodsSubject is who runs on the young nodes: "The failing pods
// run", or "Some of the failing pods run" when pods the members name
// carry no node-age fact, as replicas on older nodes do. The fact is
// not counted: a pod that began failing later carries none either.
func youngPodsSubject(members []detection.Finding) string {
	if young, all := youngPodCount(members); young > 0 && young < all {
		return "Some of the failing pods run"
	}
	return "The failing pods run"
}

// youngPodCount counts the pods the members name, once each: those a
// member places on a young node, and all of them.
func youngPodCount(members []detection.Finding) (young, all int) {
	pods := map[string]bool{}
	for _, m := range members {
		pod, ok := memberPod(m.Entity)
		if !ok {
			continue
		}
		_, _, onYoung := youngNodeOf(m)
		pods[pod] = pods[pod] || onYoung
	}
	for _, onYoung := range pods {
		all++
		if onYoung {
			young++
		}
	}
	return young, all
}

// memberPod is the pod a pod or container member is about.
func memberPod(id inventory.EntityID) (string, bool) {
	switch id.Kind {
	case kube.KindPod:
		return id.Namespace + "/" + id.Name, true
	case kube.KindContainer:
		pod, _ := splitContainer(id.Name)
		return id.Namespace + "/" + pod, true
	}
	return "", false
}

// youngNodeOf reads the node-age evidence: the node and the minutes.
func youngNodeOf(m detection.Finding) (string, int, bool) {
	node, raw, ok := strings.Cut(evidence(m, detection.EvidenceYoungNode),
		" ")
	after, err := strconv.Atoi(raw)
	return node, after, ok && err == nil && node != ""
}
