package app

import (
	"encoding/json"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/storage"
)

// stateSampleWindows holds the log sample windows (kube.SampleStore) in
// the state bucket, one value for all of them. The round bounds it: at
// most 256 workloads with a burst, a failing call or a name that did not
// resolve, of at most 65 windows of numbers and a few clipped lines.
const stateSampleWindows = "logsample.windows"

// sampleWindowsState is the stored value. Every field is optional: a
// missing or undecodable value restores nothing.
type sampleWindowsState struct {
	Workloads []sampleWorkloadState `json:"workloads,omitempty"`
}

// sampleWorkloadState is one workload's windows, oldest first.
type sampleWorkloadState struct {
	Workload string              `json:"workload,omitempty"`
	Windows  []sampleWindowState `json:"windows,omitempty"`
}

// sampleWindowState is one window.
type sampleWindowState struct {
	At         time.Time         `json:"at,omitzero"`
	Errors     int               `json:"errors,omitempty"`
	Burst      bool              `json:"burst,omitempty"`
	Pod        string            `json:"pod,omitempty"`
	Turn       int               `json:"turn,omitempty"`
	Calls      []sampleCallState `json:"calls,omitempty"`
	Told       string            `json:"told,omitempty"`
	Warned     bool              `json:"warned,omitempty"`
	Missing    string            `json:"missing,omitempty"`
	Unresolved map[string]string `json:"unresolved,omitempty"`
}

// sampleCallState is one failing call of a window and its run.
type sampleCallState struct {
	Line      string    `json:"line,omitempty"`
	Since     time.Time `json:"since,omitzero"`
	Run       int       `json:"run,omitempty"`
	FromStart bool      `json:"fromStart,omitempty"`
}

// sampleWindowStore keeps the windows in the state file.
type sampleWindowStore struct {
	values storage.Keyed[json.RawMessage]
}

// newSampleWindowStore returns the store, or nil without a state file:
// the windows then live for the session only.
func newSampleWindowStore(s *storage.Store) kube.SampleStore {
	if s == nil {
		return nil
	}
	return sampleWindowStore{values: storage.StateValues[json.RawMessage](s)}
}

// LoadSamples implements kube.SampleStore. A workload key that does not
// parse is skipped; the round checks the rest.
func (k sampleWindowStore) LoadSamples() ([]kube.SavedSample, error) {
	var saved sampleWindowsState
	if _, err := getRaw(k.values, stateSampleWindows, &saved); err != nil {
		return nil, err
	}
	out := make([]kube.SavedSample, 0, len(saved.Workloads))
	for _, w := range saved.Workloads {
		id, ok := inventory.ParseEntityID(w.Workload)
		if !ok {
			continue
		}
		sample := kube.SavedSample{Workload: id,
			Windows: make([]kube.SavedWindow, 0, len(w.Windows))}
		for _, s := range w.Windows {
			sample.Windows = append(sample.Windows, savedWindow(s))
		}
		out = append(out, sample)
	}
	return out, nil
}

// SaveSamples implements kube.SampleStore.
func (k sampleWindowStore) SaveSamples(samples []kube.SavedSample) error {
	saved := sampleWindowsState{
		Workloads: make([]sampleWorkloadState, 0, len(samples))}
	for _, sample := range samples {
		w := sampleWorkloadState{Workload: sample.Workload.String(),
			Windows: make([]sampleWindowState, 0, len(sample.Windows))}
		for _, s := range sample.Windows {
			w.Windows = append(w.Windows, windowState(s))
		}
		saved.Workloads = append(saved.Workloads, w)
	}
	return putRaw(k.values, stateSampleWindows, saved)
}

func savedWindow(s sampleWindowState) kube.SavedWindow {
	out := kube.SavedWindow{At: s.At, Errors: s.Errors, Burst: s.Burst,
		Pod: s.Pod, Turn: s.Turn, Told: s.Told, Warned: s.Warned,
		Missing: s.Missing, Unresolved: s.Unresolved}
	for _, c := range s.Calls {
		out.Calls = append(out.Calls, kube.SavedCall{Line: c.Line,
			Since: c.Since, Run: c.Run, FromStart: c.FromStart})
	}
	return out
}

func windowState(s kube.SavedWindow) sampleWindowState {
	out := sampleWindowState{At: s.At.UTC(), Errors: s.Errors,
		Burst: s.Burst, Pod: s.Pod, Turn: s.Turn, Told: s.Told,
		Warned: s.Warned, Missing: s.Missing, Unresolved: s.Unresolved}
	for _, c := range s.Calls {
		since := c.Since
		if !since.IsZero() {
			since = since.UTC()
		}
		out.Calls = append(out.Calls, sampleCallState{Line: c.Line,
			Since: since, Run: c.Run, FromStart: c.FromStart})
	}
	return out
}
