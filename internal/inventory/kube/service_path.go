package kube

import (
	"context"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// The path a call to a Service takes, tested part by part when a call to
// it fails: the Service's name, its address, and its Ready pods directly.
// Where one part answers and another does not, the fault is between them.
// Each part is one DNS lookup or one TCP connect that sends nothing.
const (
	// servicePathTimeout bounds each part; they run at the same time.
	servicePathTimeout = 2 * time.Second
	// maxPathPods bounds the pods dialled, one per node first.
	maxPathPods = 4
)

// PathPod is how one Ready pod behind a Service answered.
type PathPod struct {
	Node             string
	Reached, Refused bool
}

// ServicePathResult is what kwatch saw of a Service from its own pod.
type ServicePathResult struct {
	Service inventory.EntityID
	Port    int
	// NameMissing is true when the DNS server says the name does not
	// exist, NameUnanswered when it gave no answer.
	NameMissing, NameUnanswered bool
	// Address is the Service's virtual address, Reached whether it
	// accepted a connection, Refused whether it was refused.
	Address          string
	Reached, Refused bool
	Pods             []PathPod
}

// ServicePath tests the path to a Service from kwatch's pod.
type ServicePath struct {
	Model    inventory.Reader
	Resolver Resolver
	Dial     func(context.Context, string, string) (net.Conn, error)
}

// Check tests service on port. ok is false when the test could mislead: a
// Service without an address of its own or that asks not to be probed, a
// target port known only by name, no Ready pod, or a NetworkPolicy that
// restricts a pod behind it, which may refuse kwatch and nobody else.
func (c ServicePath) Check(
	ctx context.Context, service inventory.EntityID, port int,
) (ServicePathResult, bool) {
	out := ServicePathResult{Service: service, Port: port}
	if c.Model == nil || c.Resolver == nil {
		return out, false
	}
	entity, found := c.Model.Entity(service)
	out.Address = entityText(entity, AttrClusterIP)
	skip, _ := entity.Attribute(AttrSkipProbe)
	if yes, _ := skip.Value.AsBool(); !found || yes ||
		net.ParseIP(out.Address) == nil {
		return out, false
	}
	to := tcpTargetPort(entityText(entity, AttrPorts), port)
	pods, ok := c.pathPods(service)
	if to == 0 || !ok {
		return out, false
	}
	out.Pods = make([]PathPod, len(pods))
	var wait sync.WaitGroup
	wait.Go(func() {
		out.NameMissing, out.NameUnanswered = c.lookup(ctx, service)
	})
	wait.Go(func() {
		out.Reached, out.Refused = c.connect(ctx, out.Address, port)
	})
	for i, pod := range pods {
		wait.Go(func() {
			reached, refused := c.connect(ctx, pod.ip, to)
			out.Pods[i] = PathPod{Node: pod.node, Reached: reached,
				Refused: refused}
		})
	}
	wait.Wait()
	return out, ctx.Err() == nil
}

type pathPod struct{ ip, node string }

// pathPods are up to maxPathPods Ready pods of the Service, as many nodes
// as possible first. ok is false without any, or when a NetworkPolicy
// restricts one of its pods.
func (c ServicePath) pathPods(service inventory.EntityID) ([]pathPod, bool) {
	seen := map[string]int{}
	type ranked struct {
		pathPod
		turn int
	}
	var out []ranked
	for _, id := range SelectedPodsOf(c.Model, service) {
		facts, ok := podFactsOf(c.Model, id)
		if !ok || facts.ip == nil ||
			SensitiveProbeAddress(facts.ip) {
			continue
		}
		if len(policiesSelecting(c.Model, facts, false)) > 0 {
			return nil, false
		}
		entity, _ := c.Model.Entity(id)
		ready, _ := entity.Attribute(AttrReady)
		if yes, _ := ready.Value.AsBool(); !yes {
			continue
		}
		node := NodeOfPod(c.Model, id)
		out = append(out, ranked{pathPod{facts.ip.String(), node},
			seen[node]})
		seen[node]++
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].turn < out[j].turn
	})
	pods := make([]pathPod, 0, maxPathPods)
	for _, p := range out[:min(len(out), maxPathPods)] {
		pods = append(pods, p.pathPod)
	}
	return pods, len(pods) > 0
}

// NodeOfPod is the name of the node pod runs on, empty when unknown.
func NodeOfPod(model inventory.Reader, pod inventory.EntityID) string {
	for _, node := range model.Related(pod, inventory.RunsOn,
		inventory.Outgoing) {
		return node.Name
	}
	return ""
}

func (c ServicePath) lookup(
	ctx context.Context, service inventory.EntityID,
) (missing, unanswered bool) {
	ctx, cancel := context.WithTimeout(ctx, servicePathTimeout)
	defer cancel()
	_, err := c.Resolver.LookupHost(ctx,
		service.Name+"."+service.Namespace+".svc")
	if err == nil {
		return false, false
	}
	missing = lookupFailure(err) == "no such host"
	return missing, !missing
}

func (c ServicePath) connect(
	ctx context.Context, ip string, port int,
) (reached, refused bool) {
	dial := c.Dial
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	ctx, cancel := context.WithTimeout(ctx, servicePathTimeout)
	defer cancel()
	err := closeDialed(dial(ctx, "tcp",
		net.JoinHostPort(ip, strconv.Itoa(port))))
	if err == nil {
		return true, false
	}
	return false, strings.Contains(strings.ToLower(err.Error()), "refused")
}

// tcpTargetPort is the number of the pod port a Service's TCP port sends
// to, zero when the Service has no such port or names its target.
func tcpTargetPort(ports string, port int) int {
	for _, entry := range strings.Split(ports, ",") {
		spec, to, _ := strings.Cut(entry, "->")
		number, proto, _ := strings.Cut(spec, "/")
		if number == strconv.Itoa(port) && proto == "TCP" {
			target, _ := strconv.Atoi(to)
			return target
		}
	}
	return 0
}
