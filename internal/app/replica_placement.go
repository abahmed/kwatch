package app

import (
	"context"
	"slices"
	"strconv"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	corev1client "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/dashboard"
	"github.com/abahmed/kwatch/internal/status"
)

const (
	// clusterZonesEvery spaces the reads of every node's zone.
	clusterZonesEvery = 10 * time.Minute
	placementTimeout  = 10 * time.Second
)

// placement is where the replicas run: how many are wanted, the
// distinct zones of the placed ones, how many zones the cluster's nodes
// are in, and the one line /status and the dashboard show when a zone
// outage stops kwatch.
type placement struct {
	desired      int
	zones        []string
	clusterZones int
	warning      string
}

// assessPlacement judges the zone of each placed replica ("" unknown)
// against the cluster's zones. It warns only when two or more replicas
// are wanted and placed and all of them are in one known zone.
func assessPlacement(
	desired int, podZones, clusterZones []string,
) placement {
	out := placement{desired: desired, zones: distinctZones(podZones),
		clusterZones: len(distinctZones(clusterZones))}
	if desired < 2 || len(podZones) < 2 || len(out.zones) != 1 ||
		slices.Contains(podZones, "") {
		return out
	}
	text := "All " + strconv.Itoa(len(podZones)) + " replicas"
	if len(podZones) < desired {
		text = "All " + strconv.Itoa(len(podZones)) + " scheduled replicas"
	}
	text += " run in zone " + out.zones[0]
	if out.clusterZones <= 1 {
		text += ", the cluster's only zone"
	} else {
		text += " of the cluster's " + strconv.Itoa(out.clusterZones) +
			" zones"
	}
	out.warning = text + "; a zone outage stops kwatch."
	return out
}

// distinctZones is the sorted known zones of zones.
func distinctZones(zones []string) []string {
	var out []string
	for _, z := range zones {
		if z != "" && !slices.Contains(out, z) {
			out = append(out, z)
		}
	}
	slices.Sort(out)
	return out
}

// nodeZone is the zone label of a node, "" without one.
func nodeZone(node *corev1.Node) string {
	return node.Labels[corev1.LabelTopologyZone]
}

// zoneTracker learns the zones of the replicas' nodes (one read per
// node, kept while a replica runs there) and of the whole cluster (one
// list every clusterZonesEvery, from the API server's cache).
type zoneTracker struct {
	nodes corev1client.NodeInterface
	// byNode is the zone of each node a replica ran on last pass.
	byNode   map[string]string
	cluster  []string
	listedAt time.Time
}

func newZoneTracker(nodes corev1client.NodeInterface) *zoneTracker {
	return &zoneTracker{nodes: nodes, byNode: map[string]string{}}
}

// assess is the placement of the placed replicas among pods.
func (z *zoneTracker) assess(
	ctx context.Context, now time.Time, desired int, pods []corev1.Pod,
) placement {
	return assessPlacement(desired, z.podZones(ctx, pods),
		z.clusterZones(ctx, now))
}

// podZones is the zone of each scheduled, live pod; "" when its node
// cannot be read.
func (z *zoneTracker) podZones(
	ctx context.Context, pods []corev1.Pod,
) []string {
	seen := map[string]string{}
	var out []string
	for i := range pods {
		pod := &pods[i]
		node := pod.Spec.NodeName
		if node == "" || pod.DeletionTimestamp != nil {
			continue
		}
		zone, ok := z.byNode[node]
		if !ok {
			zone, ok = z.readZone(ctx, node)
		}
		if ok {
			seen[node] = zone
		}
		out = append(out, zone)
	}
	z.byNode = seen
	return out
}

func (z *zoneTracker) readZone(
	ctx context.Context, name string,
) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, placementTimeout)
	defer cancel()
	node, err := z.nodes.Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		klog.V(2).InfoS("could not read the zone of a replica's node",
			"component", "replica", "node", name, "err", err)
		return "", false
	}
	return nodeZone(node), true
}

// clusterZones is every node's zone, listed again after
// clusterZonesEvery; a failed list keeps the last one until then.
func (z *zoneTracker) clusterZones(
	ctx context.Context, now time.Time,
) []string {
	if !z.listedAt.IsZero() && now.Sub(z.listedAt) < clusterZonesEvery {
		return z.cluster
	}
	z.listedAt = now
	ctx, cancel := context.WithTimeout(ctx, placementTimeout)
	defer cancel()
	list, err := z.nodes.List(ctx, metav1.ListOptions{ResourceVersion: "0"})
	if err != nil {
		klog.V(2).InfoS("could not list the cluster's zones",
			"component", "replica", "err", err)
		return z.cluster
	}
	zones := make([]string, 0, len(list.Items))
	for i := range list.Items {
		zones = append(zones, nodeZone(&list.Items[i]))
	}
	z.cluster = distinctZones(zones)
	return z.cluster
}

// statusReplicas is the replicas part of /status while this pod leads
// and has looked at its replicas; nil otherwise.
func (r *replicas) statusReplicas() *status.Replicas {
	if r == nil || r.watch == nil {
		return nil
	}
	source, where := r.source.Load(), r.duties.placement()
	if source == nil || where == nil {
		return nil
	}
	return &status.Replicas{Leader: r.watch.identity,
		Expected: max(where.desired-1, 0),
		Synced:   syncedStandbys(source), Zones: where.zones,
		ClusterZones: where.clusterZones, Warning: where.warning}
}

// withReplicas adds the replicas part to every report of source.
func (r *replicas) withReplicas(
	source func() status.Report,
) func() status.Report {
	if r == nil {
		return source
	}
	return func() status.Report {
		report := source()
		report.Replicas = r.statusReplicas()
		return report
	}
}

// placeStandbys adds where the replicas run to the dashboard's view.
func (r *replicas) placeStandbys(out *dashboard.Standbys) {
	if where := r.duties.placement(); where != nil {
		out.Zones, out.Warning = where.zones, where.warning
	}
}
