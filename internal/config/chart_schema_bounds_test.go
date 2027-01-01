package config

import (
	"encoding/json"
	"os"
	"testing"
)

// schemaNumber is the part of a chart schema node that bounds an
// integer: a minimum, a maximum and alternatives.
type schemaNumber struct {
	Const   *float64       `json:"const"`
	Minimum *float64       `json:"minimum"`
	Maximum *float64       `json:"maximum"`
	AnyOf   []schemaNumber `json:"anyOf"`
}

// admits reports whether the node accepts v.
func (n schemaNumber) admits(v float64) bool {
	if n.Const != nil && v != *n.Const {
		return false
	}
	if n.Minimum != nil && v < *n.Minimum {
		return false
	}
	if n.Maximum != nil && v > *n.Maximum {
		return false
	}
	if len(n.AnyOf) == 0 {
		return true
	}
	for _, alt := range n.AnyOf {
		if alt.admits(v) {
			return true
		}
	}
	return false
}

// chartSchemaNode reads one node of deploy/chart/values.schema.json by
// its property path.
func chartSchemaNode(t *testing.T, path ...string) schemaNumber {
	t.Helper()
	raw, err := os.ReadFile("../../deploy/chart/values.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	node := json.RawMessage(raw)
	for _, name := range path {
		var props struct {
			Properties map[string]json.RawMessage `json:"properties"`
		}
		if err := json.Unmarshal(node, &props); err != nil {
			t.Fatal(err)
		}
		next, ok := props.Properties[name]
		if !ok {
			t.Fatalf("chart schema has no %v", path)
		}
		node = next
	}
	var out schemaNumber
	if err := json.Unmarshal(node, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestChartSchemaBoundsMatchValidation: a value the chart schema accepts
// must not stop kwatch at startup, and the schema must not refuse a
// value kwatch accepts. Otherwise helm installs a release whose pod
// never starts.
func TestChartSchemaBoundsMatchValidation(t *testing.T) {
	cases := []struct {
		name   string
		path   []string
		set    func(*Config, int)
		probes []int
	}{
		{"state.maxSizeMiB",
			[]string{"config", "state", "maxSizeMiB"},
			func(c *Config, v int) { c.State.MaxSizeMiB = v },
			[]int{-1, 0, 1, 100, 255, 256, 512, 16384, 16385}},
		{"heartbeatMonitor.interval",
			[]string{"config", "heartbeatMonitor", "interval"},
			setHeartbeatInterval,
			[]int{-1, 0, 1, 10, 29, 30, 300}},
	}
	for _, tc := range cases {
		node := chartSchemaNode(t, tc.path...)
		for _, v := range tc.probes {
			cfg := DefaultConfig()
			tc.set(cfg, v)
			kwatch := len(Validate(cfg)) == 0
			if chart := node.admits(float64(v)); chart != kwatch {
				t.Errorf("%s %d: chart schema accepts %t, kwatch "+
					"accepts %t", tc.name, v, chart, kwatch)
			}
		}
	}
}

func setHeartbeatInterval(c *Config, v int) {
	c.HeartbeatMonitor = HeartbeatMonitor{
		Enabled: true, URL: "https://hc.example.com/ping", Interval: v}
}
