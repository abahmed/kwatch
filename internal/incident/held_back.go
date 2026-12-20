package incident

import "time"

// HeldWhy says what held back an incident people were already told
// about: a silence rule, a maintenance annotation, or an
// acknowledgement. The incident is told the same way up to then; its
// recovery is still posted in its thread and says what held it back,
// so the thread never ends on an unexplained "healthy again" after
// kwatch went quiet.
type HeldWhy string

// The reasons an incident is held back after it was told.
const (
	HeldSilenced     HeldWhy = "silenced"
	HeldMaintenance  HeldWhy = "maintenance"
	HeldAcknowledged HeldWhy = "acknowledged"
)

// HeldBack is a hold on a told incident, as a resolve quotes it.
type HeldBack struct {
	Why HeldWhy
	// Since is when kwatch first saw the hold; zero when it is not
	// known (kwatch restarted since).
	Since time.Time `json:",omitzero"`
	// Note is the text of an acknowledgement.
	Note string `json:",omitempty"`
}

// ToldLive returns the live incidents people were told about, with
// their members, so the pipeline can see what holds them back. An
// incident whose announcement was dropped is not one of them: nobody
// was told, so its recovery stays quiet.
func (m *Manager) ToldLive() []Incident {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Incident
	for _, id := range m.liveIDs() {
		p := m.incidents[id]
		if p.Scope == ScopeIn && p.sent.told && p.State != Settling &&
			p.State != Resolved {
			out = append(out, p.Snapshot())
		}
	}
	return out
}
