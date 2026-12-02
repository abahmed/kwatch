package app

import (
	"encoding/json"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/storage"
)

// stateKeptLogs holds the crash-log lines kept as evidence (kube.LogKeep)
// in the state bucket, one value for all of them. The keep bounds it:
// at most 256 containers of 50 lines of at most 259 bytes, read in the
// last 24 hours, already redacted when read.
const stateKeptLogs = "crashlogs.kept"

// keptLogsState is the stored value. Every field is optional: a missing
// or undecodable value restores nothing.
type keptLogsState struct {
	Logs []keptLogState `json:"logs,omitempty"`
}

// keptLogState is one container's kept lines.
type keptLogState struct {
	Container string    `json:"container,omitempty"`
	Previous  bool      `json:"previous,omitempty"`
	At        time.Time `json:"at,omitzero"`
	Lines     []string  `json:"lines,omitempty"`
}

// keptLogStore keeps the kept lines in the state file.
type keptLogStore struct {
	values storage.Keyed[json.RawMessage]
}

// newKeptLogStore returns the store, or nil without a state file: the
// kept lines then live for the session only.
func newKeptLogStore(s *storage.Store) kube.KeptLogStore {
	if s == nil {
		return nil
	}
	return keptLogStore{values: storage.StateValues[json.RawMessage](s)}
}

// LoadKept implements kube.KeptLogStore. A container key that does not
// parse is skipped; the keep checks the rest.
func (k keptLogStore) LoadKept() ([]kube.KeptLog, error) {
	var saved keptLogsState
	if _, err := getRaw(k.values, stateKeptLogs, &saved); err != nil {
		return nil, err
	}
	out := make([]kube.KeptLog, 0, len(saved.Logs))
	for _, l := range saved.Logs {
		id, ok := inventory.ParseEntityID(l.Container)
		if !ok {
			continue
		}
		out = append(out, kube.KeptLog{Container: id,
			Previous: l.Previous, At: l.At, Lines: l.Lines})
	}
	return out, nil
}

// SaveKept implements kube.KeptLogStore.
func (k keptLogStore) SaveKept(logs []kube.KeptLog) error {
	saved := keptLogsState{Logs: make([]keptLogState, 0, len(logs))}
	for _, l := range logs {
		saved.Logs = append(saved.Logs, keptLogState{
			Container: l.Container.String(), Previous: l.Previous,
			At: l.At.UTC(), Lines: l.Lines})
	}
	return putRaw(k.values, stateKeptLogs, saved)
}
