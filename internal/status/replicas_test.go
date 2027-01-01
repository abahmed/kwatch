package status

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReplicasSectionSaysWhereTheReplicasStand(t *testing.T) {
	cases := map[string]struct {
		replicas *Replicas
		want     string
	}{
		"leader alone": {&Replicas{Leader: "kwatch-0"},
			"\nReplicas: leader kwatch-0, no standbys\n"},
		"standbys behind": {&Replicas{Leader: "kwatch-1", Expected: 2,
			Synced: 1, Zones: []string{"a", "b"}, ClusterZones: 3},
			"\nReplicas: leader kwatch-1, 1 of 2 standbys synced\n" +
				"  Zones: a, b\n"},
		"one zone": {&Replicas{Leader: "kwatch-0", Expected: 1,
			Synced: 1, Zones: []string{"eu-west-1b"}, ClusterZones: 1,
			Warning: "All 2 replicas run in zone eu-west-1b, the " +
				"cluster's only zone; a zone outage stops kwatch."},
			"\nReplicas: leader kwatch-0, 1 of 1 standby synced\n" +
				"  Zone: eu-west-1b\n" +
				"  All 2 replicas run in zone eu-west-1b, the " +
				"cluster's only zone; a zone outage stops kwatch.\n"},
		"more synced than asked": {&Replicas{Leader: "kwatch-0",
			Expected: 1, Synced: 2},
			"Replicas: leader kwatch-0, 1 of 1 standby synced\n"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			text := Report{At: testNow, Replicas: c.replicas}.Text()
			if !strings.Contains(text, c.want) {
				t.Fatalf("missing %q in:\n%s", c.want, text)
			}
		})
	}
}

func TestReplicasSectionIsAbsentOutsideReplicaMode(t *testing.T) {
	r := Report{At: testNow}
	if strings.Contains(r.Text(), "Replicas") {
		t.Fatalf("replicas printed:\n%s", r.Text())
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "replicas") {
		t.Fatalf("replicas in JSON: %s", data)
	}
}

func TestReplicasJSONShape(t *testing.T) {
	data, err := json.Marshal(Report{Replicas: &Replicas{
		Leader: "kwatch-0", Expected: 1, Zones: []string{"a"},
		ClusterZones: 1, Warning: "w"}})
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Replicas map[string]any `json:"replicas"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"expected", "synced", "leader", "zones",
		"clusterZones", "warning"} {
		if _, ok := got.Replicas[key]; !ok {
			t.Errorf("missing key %q in %s", key, data)
		}
	}
}
