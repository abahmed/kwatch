package license

import (
	"context"
	"errors"

	"k8s.io/klog/v2"
)

func (m *Manager) signedRequest(
	ctx context.Context, b Binding, leaseIat int64,
) SignedRequest {
	return SignedRequest{
		LID: b.LID, ClusterUUID: b.ClusterUUID, ClusterProof: b.ClusterProof,
		LeaseIat: leaseIat, TS: m.serverNow(),
		Version: m.cfg.Version, NodeCount: m.nodeCount(ctx),
	}
}

func (m *Manager) activate(ctx context.Context, b Binding) error {
	res, err := m.timedActivate(ctx, b, m.cfg.Client.Activate)
	return m.handle(res, err, b)
}

// sync renews a valid cached lease, or activates when there is none or
// the server refused the last one.
func (m *Manager) sync(ctx context.Context, b Binding) error {
	m.mu.Lock()
	lease, priv := m.lease, m.priv
	refused := m.refusalLocked(b.ClusterUUID).Verdict != VerdictNone
	m.mu.Unlock()

	cur, err := m.v.VerifyLease(lease, b, m.effective())
	if err != nil || refused {
		return m.activate(ctx, b)
	}
	res, err := m.signedCall(ctx, b, cur.Iat,
		func(req SignedRequest) (Result, error) {
			return m.cfg.Client.Renew(ctx, priv, req)
		})
	if _, signed := m.refused(res, b); !signed &&
		errors.Is(err, ErrUnauthorized) {
		// The binding is gone (for example after a transfer): activate once.
		return m.activate(ctx, b)
	}
	return m.handle(res, err, b)
}

// handle applies a server response. Only the srv_time inside a lease that
// verified moves the clock guard; the response body's own srv_time is
// unsigned and error responses are never trusted for time.
func (m *Manager) handle(res Result, callErr error, b Binding) error {
	m.noteServerTime(res.SrvTime)
	m.mu.Lock()
	defer m.mu.Unlock()
	if callErr != nil {
		err := m.errorAnswerLocked(res, callErr, b)
		m.persistLocked()
		return err
	}
	lease, err := m.v.verifyLeaseSigned(res.Lease, b)
	if err == nil {
		if lease.SrvTime > 0 {
			m.observeServerTimeLocked(lease)
		}
		_, err = checkLeaseWindow(lease, m.clock.Effective(m.nowLocked()))
	}
	if err != nil {
		m.persistLocked()
		return unusableLease(err)
	}
	m.lease = res.Lease
	m.setRefusalLocked(RefusalRecord{})
	m.persistLocked()
	m.recordReportedLocked()
	return nil
}

func (m *Manager) persistLocked() {
	if m.cfg.LeaseStore == nil {
		return
	}
	if err := m.cfg.LeaseStore.SaveLease(m.lease, m.clock); err != nil {
		klog.ErrorS(err, "persist license lease", "component", "license")
		return
	}
	m.savedMax = m.clock.MaxSeen
}

// CheckDeactivated picks up a release made by another process (see
// Config.DeactivatedAt): the cached lease is dropped and the status falls
// back to pending, which does not watch. It is cheap to call on every
// status tick.
func (m *Manager) CheckDeactivated(ctx context.Context) {
	if m.applyDeactivation(ctx) {
		m.refresh(ctx)
	}
}

func (m *Manager) applyDeactivation(ctx context.Context) bool {
	if m.cfg.Key == "" || m.cfg.DeactivatedAt == nil {
		return false
	}
	at, err := m.cfg.DeactivatedAt(ctx)
	if err != nil {
		klog.V(2).InfoS("read license deactivation marker failed",
			"component", "license", "err", err.Error())
		return false
	}
	if at.IsZero() {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	changed := false
	if iat, ok := leaseIssuedAt(m.lease); ok && iat <= at.Unix() {
		m.lease = ""
		m.persistLocked()
		changed = true
	}
	if !at.Before(m.cfg.ProcessStart) && at.After(m.movedAt) &&
		!m.released {
		m.released, changed = true, true
	}
	return changed
}

// leaseIssuedAt reads iat from our own cached lease without verifying it:
// the value only decides whether to drop that lease.
func leaseIssuedAt(s string) (int64, bool) {
	payload, _, err := split(leasePrefix, s)
	if err != nil {
		return 0, false
	}
	l, err := decodeLease(payload)
	return l.Iat, err == nil
}
