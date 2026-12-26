package license

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"k8s.io/klog/v2"
)

// RefusalNotice is how long a running kwatch keeps watching after a
// verified refusal.
const RefusalNotice = 7 * 24 * time.Hour

// RefusalRecord is a verified refusal and its deadline. It is persisted,
// so a restart neither forgets the refusal nor starts the notice again.
type RefusalRecord struct {
	Verdict Verdict `json:"verdict"`
	// LID, Key and Cluster say what was refused. A record for another
	// license, key or cluster says nothing about this one.
	LID     string    `json:"lid"`
	Key     string    `json:"key"`
	Cluster string    `json:"cluster"`
	Since   time.Time `json:"since"`
	Until   time.Time `json:"until"`
}

// RefusalStore is an optional LeaseStore extension that keeps the
// refusal in force; a zero record clears it.
type RefusalStore interface {
	LoadRefusal() (RefusalRecord, error)
	SaveRefusal(r RefusalRecord) error
}

// RefusedError is a refusal the license server signed for this license,
// cluster and request.
type RefusedError struct{ Verdict Verdict }

func (e RefusedError) Error() string {
	return "license: refused by the server: " + string(e.Verdict)
}

// unsignedError is an error answer without a valid signed refusal. It
// counts as no answer, whatever it says.
type unsignedError struct{ err error }

func (e unsignedError) Error() string {
	return "license: ignored an unsigned refusal: " + e.err.Error()
}

func (e unsignedError) Unwrap() error { return e.err }

// keyMark identifies a key in a RefusalRecord without revealing it.
func keyMark(key string) string {
	sum := sha256.Sum256([]byte("kwatch-refused-key:" + key))
	return hex.EncodeToString(sum[:8])
}

// loadRefusalLocked reads the persisted refusal. The caller holds m.mu.
func (m *Manager) loadRefusalLocked() {
	store, ok := m.cfg.LeaseStore.(RefusalStore)
	if !ok {
		return
	}
	r, err := store.LoadRefusal()
	if err != nil {
		klog.ErrorS(err, "load the license refusal", "component", "license")
		return
	}
	m.refusal = r
}

// refusalLocked is the refusal in force for this license, key and
// cluster; zero when there is none. The caller holds m.mu.
func (m *Manager) refusalLocked(clusterUUID string) RefusalRecord {
	r := m.refusal
	if r.LID != m.lid || r.Cluster != clusterUUID ||
		r.Key != keyMark(m.cfg.Key) {
		return RefusalRecord{}
	}
	return r
}

// refused verifies the refusal in an error answer. Only a refusal that
// verifies counts.
func (m *Manager) refused(res Result, b Binding) (Verdict, bool) {
	verdict, err := m.v.VerifyRefusal(
		res.Refusal, b.LID, b.ClusterUUID, res.Nonce)
	return verdict, err == nil
}

// noteRefusalLocked records a verified refusal. The first one gives a
// kwatch that is watching RefusalNotice; one that never started, or whose
// lease is over, gets none. A later answer changes the reason, never the
// deadline. The caller holds m.mu.
func (m *Manager) noteRefusalLocked(verdict Verdict, b Binding) {
	r := m.refusalLocked(b.ClusterUUID)
	if r.Verdict == verdict {
		return
	}
	if r.Verdict == VerdictNone {
		now := m.clock.Effective(m.nowLocked())
		r = RefusalRecord{LID: b.LID, Cluster: b.ClusterUUID,
			Key: keyMark(m.cfg.Key), Since: now, Until: now}
		if _, err := m.v.leaseForCluster(m.lease, b, now); err == nil {
			r.Until = now.Add(RefusalNotice)
		}
	}
	r.Verdict = verdict
	m.setRefusalLocked(r)
}

// setRefusalLocked replaces the refusal in memory and in the store. The
// caller holds m.mu.
func (m *Manager) setRefusalLocked(r RefusalRecord) {
	if m.refusal == r {
		return
	}
	m.refusal = r
	store, ok := m.cfg.LeaseStore.(RefusalStore)
	if !ok {
		return
	}
	if err := store.SaveRefusal(r); err != nil {
		klog.ErrorS(err, "persist the license refusal",
			"component", "license")
	}
}

// errorAnswerLocked turns an error answer into what the manager acts on:
// a RefusedError for a verified refusal, otherwise an error that changes
// nothing. The caller holds m.mu.
func (m *Manager) errorAnswerLocked(
	res Result, callErr error, b Binding,
) error {
	if verdict, ok := m.refused(res, b); ok {
		m.noteRefusalLocked(verdict, b)
		return RefusedError{Verdict: verdict}
	}
	if IsTransient(callErr) || errors.Is(callErr, ErrUnauthorized) {
		return callErr
	}
	return unsignedError{err: callErr}
}

// unusableLease wraps why a lease the server sent cannot be used.
func unusableLease(err error) error {
	return fmt.Errorf("license: server returned an unusable lease: %w", err)
}
