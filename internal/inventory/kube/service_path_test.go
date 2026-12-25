package kube

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
)

// pathModel is a Service db (10.96.0.9:5432 to 5000) with a Ready pod on
// each of two nodes and one that is not Ready.
func pathModel(t *testing.T) (*inventory.Model, inventory.EntityID) {
	t.Helper()
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m := inventory.NewModel(inventory.Options{})
	apply := func(o inventory.Observation) {
		o.Source, o.At = "test", at
		_, err := m.Apply(o)
		require.NoError(t, err)
	}
	put := func(id inventory.EntityID, attrs map[string]inventory.Value) {
		apply(inventory.Observation{Kind: inventory.Observed, Entity: id,
			Attributes: attrs})
	}
	service := inventory.CoreID(KindService, "data", "db")
	put(service, map[string]inventory.Value{
		AttrClusterIP: inventory.Text("10.96.0.9"),
		AttrPorts:     inventory.Text("5432/TCP->5000,53/UDP->53"),
		AttrSelector:  inventory.Text("app=db")})
	for i, ip := range []string{"10.1.0.1", "10.1.1.1", "10.1.1.2"} {
		node := []string{"n1", "n2", "n2"}[i]
		pod := inventory.CoreID(KindPod, "data", "db-"+ip)
		put(pod, map[string]inventory.Value{
			AttrPodIP:  inventory.Text(ip),
			AttrReady:  inventory.Bool(i < 2),
			AttrLabels: inventory.Text("app=db")})
		apply(inventory.Observation{Kind: inventory.Related, Entity: pod,
			Relation: inventory.RunsOn, Targets: []inventory.EntityID{
				inventory.CoreID(KindNode, "", node)}})
	}
	return m, service
}

type namesOf map[string]error

func (n namesOf) LookupHost(
	_ context.Context, host string,
) ([]string, error) {
	return []string{"10.96.0.9"}, n[host]
}

func TestServicePathTestsEachPart(t *testing.T) {
	m, service := pathModel(t)
	refused := errors.New("connect: connection refused")
	c := ServicePath{Model: m, Resolver: namesOf{"db.data.svc": &net.DNSError{
		IsNotFound: true}}, Dial: func(
		_ context.Context, _, address string,
	) (net.Conn, error) {
		switch address {
		case "10.1.0.1:5000":
			client, server := net.Pipe()
			_ = server.Close()
			return client, nil
		case "10.96.0.9:5432":
			return nil, refused
		}
		return nil, errors.New("i/o timeout")
	}}
	got, ok := c.Check(context.Background(), service, 5432)
	require.True(t, ok)
	assert.Equal(t, ServicePathResult{Service: service, Port: 5432,
		NameMissing: true, Address: "10.96.0.9", Refused: true,
		Pods: []PathPod{{Node: "n1", Reached: true}, {Node: "n2"}}}, got)

	_, ok = c.Check(context.Background(), service, 9999)
	assert.False(t, ok, "a port the Service does not have")
	_, ok = c.Check(context.Background(), service, 53)
	assert.False(t, ok, "UDP")
}

func TestServicePathLeavesARestrictedServiceAlone(t *testing.T) {
	for name, change := range map[string]inventory.Observation{
		"asks not to be probed": {Entity: inventory.CoreID(KindService,
			"data", "db"), Attributes: map[string]inventory.Value{
			AttrSkipProbe: inventory.Bool(true)}},
		"a policy guards its pods": {Entity: inventory.CoreID(
			KindNetworkPolicy, "data", "only-api"),
			Attributes: map[string]inventory.Value{
				AttrSelector:    inventory.Text("app=db"),
				AttrPolicyRules: inventory.Text(`{"i":true}`)}},
	} {
		t.Run(name, func(t *testing.T) {
			m, service := pathModel(t)
			change.Kind, change.Source = inventory.Observed, "other"
			change.At = time.Date(2026, 1, 1, 0, 1, 0, 0, time.UTC)
			_, err := m.Apply(change)
			require.NoError(t, err)
			c := ServicePath{Model: m, Resolver: namesOf{}, Dial: func(
				context.Context, string, string) (net.Conn, error) {
				t.Error("it dialled")
				return nil, errors.New("no")
			}}
			_, ok := c.Check(context.Background(), service, 5432)
			assert.False(t, ok)
		})
	}
}
