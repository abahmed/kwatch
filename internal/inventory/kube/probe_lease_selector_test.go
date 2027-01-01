package kube

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

// nodeLeaseServer lists the kubelet heartbeats of many nodes ahead of
// one other Lease, two to a page, and honours a field selector on the
// namespace as the API server does.
type nodeLeaseServer struct {
	nodes int
}

type namedLease struct{ namespace, name string }

func (s nodeLeaseServer) leases(selector fields.Selector) []namedLease {
	var all []namedLease
	for i := range s.nodes {
		all = append(all, namedLease{nodeLeaseNamespace,
			fmt.Sprintf("node-%d", i)})
	}
	all = append(all, namedLease{"ops", "operator-leader"})
	var out []namedLease
	for _, l := range all {
		if selector.Matches(fields.Set{"metadata.namespace": l.namespace,
			"metadata.name": l.name}) {
			out = append(out, l)
		}
	}
	return out
}

func (s nodeLeaseServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	selector, err := fields.ParseSelector(
		r.URL.Query().Get("fieldSelector"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	all := s.leases(selector)
	start := 0
	_, _ = fmt.Sscanf(r.URL.Query().Get("continue"), "from-%d", &start)
	end := min(start+2, len(all))
	next := ""
	if end < len(all) {
		next = fmt.Sprintf("from-%d", end)
	}
	items := make([]string, 0, end-start)
	for _, l := range all[start:end] {
		items = append(items, fmt.Sprintf(`{"metadata":{"name":%q,`+
			`"namespace":%q},"spec":{"holderIdentity":"h",`+
			`"renewTime":"2026-01-01T00:00:00.000000Z"}}`,
			l.name, l.namespace))
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintf(w, `{"apiVersion":"coordination.k8s.io/v1",`+
		`"kind":"LeaseList","metadata":{"continue":%q},"items":[%s]}`,
		next, strings.Join(items, ","))
}

// The kubelet heartbeats are one Lease per node and are never reported.
// Listed with the rest, a large cluster's heartbeats use up the scan's
// pages before the other namespaces are read; they are left out of the
// list itself.
func TestLeaseScanIsNotUsedUpByNodeHeartbeats(t *testing.T) {
	srv := httptest.NewServer(nodeLeaseServer{
		nodes: 2 * leaseScanPages * 2})
	t.Cleanup(srv.Close)
	client, err := kubernetes.NewForConfig(&rest.Config{Host: srv.URL,
		QPS: 1000, Burst: 1000})
	require.NoError(t, err)
	prober := NewProber(ProbeConfig{Client: client, Now: fixedNow})

	got := leaseNames(prober.leases(context.Background()))

	assert.Equal(t, map[string]string{"operator-leader": "observed"}, got)
}
