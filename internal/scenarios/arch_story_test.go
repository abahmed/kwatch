package scenarios

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/replay"
)

// execFormat is the kernel's words for a binary built for another CPU.
const execFormat = "exec format error"

// An image that crashes with "exec format error" in a pod on a node of
// one CPU architecture never ran ready in another pod on a node of that
// architecture in the same scenario: the story would contradict itself,
// and the message that says the image is not built for that CPU would
// be false. An image is its reference and its digest, when the scenario
// gives one.
func TestExecFormatStoriesHoldTogether(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(labelledDir, "*.jsonl"))
	require.NoError(t, err)
	for _, path := range files {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		if !bytes.Contains(data, []byte(execFormat)) {
			continue
		}
		log, err := replay.Read(bytes.NewReader(data))
		require.NoError(t, err)
		for _, problem := range archContradictions(log) {
			t.Errorf("%s: %s", filepath.Base(path), problem)
		}
	}
}

// archStory is what a log says of images and the CPUs they ran on.
type archStory struct {
	nodeArch map[string]string
	podNode  map[inventory.EntityID]string
	// ran and crashed are the pods of each image, by architecture, that
	// ran ready and that crashed with execFormat.
	ran, crashed map[archKey]map[inventory.EntityID]bool
}

// archKey is an image on an architecture.
type archKey struct{ image, arch string }

// archContradictions are the images of log that crash with execFormat
// on an architecture another pod of theirs ran ready on.
func archContradictions(log replay.Log) []string {
	s := archStory{nodeArch: map[string]string{},
		podNode: map[inventory.EntityID]string{},
		ran:     map[archKey]map[inventory.EntityID]bool{},
		crashed: map[archKey]map[inventory.EntityID]bool{}}
	for _, e := range log.Entries {
		s.read(e.Observation)
	}
	var out []string
	for key, crashed := range s.crashed {
		if otherPod(s.ran[key], crashed) {
			out = append(out, key.image+" ran ready on an "+key.arch+
				" node and crashes with \""+execFormat+
				"\" on another")
		}
	}
	sort.Strings(out)
	return out
}

// otherPod reports a pod of ran that is not one of crashed.
func otherPod(ran, crashed map[inventory.EntityID]bool) bool {
	for pod := range ran {
		if !crashed[pod] {
			return true
		}
	}
	return false
}

func (s *archStory) read(o inventory.Observation) {
	switch {
	case o.Kind == inventory.Related && o.Relation == inventory.RunsOn &&
		o.Entity.Kind == kube.KindPod && len(o.Targets) > 0:
		s.podNode[o.Entity] = o.Targets[0].Name
	case o.Kind == inventory.Observed && o.Entity.Kind == kube.KindNode:
		labels := kube.ParseLabels(
			o.Attributes[kube.AttrNodeLabels].AsText())
		s.nodeArch[o.Entity.Name] = labels["kubernetes.io/arch"]
	case o.Kind == inventory.Observed &&
		o.Entity.Kind == kube.KindContainer:
		s.readContainer(o)
	}
}

// readContainer notes a container that runs ready, or crashed with
// execFormat, on a node of a known architecture.
func (s *archStory) readContainer(o inventory.Observation) {
	podName, _, _ := strings.Cut(o.Entity.Name, "/")
	pod := inventory.CoreID(kube.KindPod, o.Entity.Namespace, podName)
	arch := s.nodeArch[s.podNode[pod]]
	if arch == "" {
		return
	}
	key := archKey{image: o.Attributes[kube.AttrImage].AsText() + "@" +
		o.Attributes[kube.AttrImageID].AsText(), arch: arch}
	if ready, _ := o.Attributes[kube.AttrReady].AsBool(); ready {
		markPod(s.ran, key, pod)
	}
	for _, attr := range []string{kube.AttrLastMessage, kube.AttrMessage} {
		if strings.Contains(o.Attributes[attr].AsText(), execFormat) {
			markPod(s.crashed, key, pod)
		}
	}
}

func markPod(
	seen map[archKey]map[inventory.EntityID]bool, key archKey,
	pod inventory.EntityID,
) {
	if seen[key] == nil {
		seen[key] = map[inventory.EntityID]bool{}
	}
	seen[key][pod] = true
}
