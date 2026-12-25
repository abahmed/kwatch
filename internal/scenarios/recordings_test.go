package scenarios

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/klog/v2"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/replay"
)

// recording is one failure recorded by others, turned into the objects,
// events and log lines a watch would have delivered.
type recording struct {
	Name  string          `json:"name"`
	Steps []recordingStep `json:"steps"`
}

type recordingStep struct {
	// At is in seconds before (negative) or after the recording was taken.
	At  int             `json:"at"`
	Op  string          `json:"op"`
	Obj json.RawMessage `json:"obj"`
}

type recordedLines struct {
	Namespace string   `json:"ns"`
	Name      string   `json:"name"`
	Pod       string   `json:"pod"`
	Container string   `json:"container"`
	Lines     []string `json:"lines"`
}

// heard is what kwatch said about a recording, for the judge outside.
type heard struct {
	Name     string         `json:"name"`
	Messages []heardMessage `json:"messages"`
}

type heardMessage struct {
	Reason string  `json:"reason"`
	Root   string  `json:"root"`
	Cause  string  `json:"cause"`
	Rule   string  `json:"rule"`
	Score  float64 `json:"score"`
	Text   string  `json:"text"`
}

// TestRecordings replays the recordings in KWATCH_RECORDINGS and writes
// what kwatch said to said.jsonl beside them. It judges nothing: the
// labels belong to whoever recorded the failures.
func TestRecordings(t *testing.T) {
	dir := os.Getenv("KWATCH_RECORDINGS")
	if dir == "" {
		t.Skip("KWATCH_RECORDINGS is not set")
	}
	if level := os.Getenv("KWATCH_RECORDINGS_LOG"); level != "" {
		var l klog.Level
		require.NoError(t, l.Set(level))
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	require.NoError(t, err)
	out, err := os.Create(filepath.Join(dir, "said.jsonl"))
	require.NoError(t, err)
	defer func() { require.NoError(t, out.Close()) }()
	encoder := json.NewEncoder(out)
	for _, file := range files {
		raw, err := os.ReadFile(file)
		require.NoError(t, err)
		var r recording
		require.NoError(t, json.Unmarshal(raw, &r), file)
		require.NoError(t, encoder.Encode(replayRecording(t, r)))
	}
	exports, err := filepath.Glob(filepath.Join(dir, "*.export"))
	require.NoError(t, err)
	for _, file := range exports {
		require.NoError(t, encoder.Encode(replayExport(t, file)))
	}
}

// replayExport replays a window `kwatch replay-export` wrote, kept with
// the extension .export.
func replayExport(t *testing.T, file string) heard {
	t.Helper()
	raw, err := os.Open(file)
	require.NoError(t, err)
	defer func() { require.NoError(t, raw.Close()) }()
	log, err := replay.Read(raw)
	require.NoError(t, err, file)
	return hear(t, filepath.Base(file), log)
}

// recordedAt is the simulated time every recording was taken at.
var recordedAt = time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC)

func replayRecording(t *testing.T, r recording) heard {
	t.Helper()
	c := newCluster(recordedAt.Add(-30*time.Minute), "")
	logs := map[inventory.EntityID][]string{}
	for _, step := range r.Steps {
		c.now = recordedAt.Add(time.Duration(step.At) * time.Second)
		deliver(t, c, step, logs)
	}
	sampled := map[inventory.EntityID][][]string{}
	for range 6 {
		for id, lines := range logs {
			sampled[id] = append(sampled[id], lines)
			c.emit(kube.LogSampleObservation(id, c.now, sampled[id]))
		}
		c.after(2 * time.Minute)
	}
	return hear(t, r.Name, c.log())
}

// hear replays log and returns what kwatch said about it.
func hear(t *testing.T, name string, log replay.Log) heard {
	t.Helper()
	opts := replay.Options{}
	result, err := replay.Run(context.Background(), log,
		withSync(newDependencies(), opts), opts)
	require.NoError(t, err, name)
	out := heard{Name: name}
	for i, m := range result.Messages {
		p := result.Decisions[i].Incident
		said := heardMessage{Reason: string(result.Decisions[i].Reason),
			Root: p.Root.String(), Text: notification.Text(m)}
		if p.Cause != nil {
			said.Cause, said.Rule = p.Cause.Root.String(), p.Cause.Rule
			said.Score = p.Cause.Score
		}
		out.Messages = append(out.Messages, said)
	}
	return out
}

func deliver(t *testing.T, c *cluster, step recordingStep,
	logs map[inventory.EntityID][]string,
) {
	t.Helper()
	if step.Op == "log" || step.Op == "crashlog" ||
		step.Op == "unreadylog" {
		var l recordedLines
		require.NoError(t, json.Unmarshal(step.Obj, &l))
		if step.Op == "crashlog" {
			c.emit(kube.CrashLogObservation(kube.ContainerID(
				l.Namespace, l.Pod, l.Container), c.now, l.Lines))
			return
		}
		if step.Op == "unreadylog" {
			c.emit(kube.ProbeLogObservation(kube.ContainerID(
				l.Namespace, l.Pod, l.Container), c.now, l.Lines))
			return
		}
		logs[inventory.CoreID(kube.KindDeployment, l.Namespace,
			l.Name)] = l.Lines
		return
	}
	if step.Op == "scheduler" {
		var l recordedLines
		require.NoError(t, json.Unmarshal(step.Obj, &l))
		c.probe(kube.Scheduler, strings.Join(l.Lines, ""))
		return
	}
	if step.Op == "proxy" {
		var l recordedLines
		require.NoError(t, json.Unmarshal(step.Obj, &l))
		c.emit(kube.ProxyStateObservation(inventory.CoreID(kube.KindNode,
			"", l.Name), strings.Join(l.Lines, ""), c.now))
		return
	}
	obj, _, err := scheme.Codecs.UniversalDeserializer().
		Decode(step.Obj, nil, nil)
	require.NoError(t, err)
	// The informer reads the addresses out of a ConfigMap and drops the rest.
	kept, err := kube.NewDigester([]byte("recording")).HashConfigMapData(obj)
	require.NoError(t, err)
	obj = kept.(runtime.Object)
	feed := map[string]func(...runtime.Object){"list": c.list,
		"create": c.create, "update": c.update}[step.Op]
	if feed == nil {
		event, ok := obj.(*corev1.Event)
		require.True(t, ok, step.Op)
		c.warn(event)
		return
	}
	feed(obj)
}
