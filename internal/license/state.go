package license

import (
	"errors"
	"time"
)

// State is the licensing state of an installation.
type State string

// States.
const (
	// StateNoKey: no license key is configured.
	StateNoKey State = "no_key"
	// StateInvalid: the key is malformed or not signed by a trusted key.
	StateInvalid State = "invalid"
	// StatePending: no usable lease yet, and no answer from the server.
	StatePending State = "pending"
	StateActive  State = "active"
	// StateGrace: the lease ended without a renewal; Grace is running.
	StateGrace State = "grace"
	// StateEnding: the server refused the license while kwatch ran. It
	// keeps watching until RefusalNotice has passed.
	StateEnding State = "ending"
	// StateRefused: the server refused the license and the notice is over,
	// or kwatch never ran with it.
	StateRefused State = "refused"
	// StateExpired: the lease and its grace ended without an answer.
	StateExpired State = "expired"
)

// Watching reports whether kwatch may monitor in this state. Only a
// missing or invalid key, a signed refusal after its notice, and the end
// of the lease say no: silence from the server never does.
func (s State) Watching() bool {
	return s == StateActive || s == StateGrace || s == StateEnding
}

// Verdict is why the license server refused a license.
type Verdict string

// Verdicts a signed refusal carries.
const (
	VerdictNone           Verdict = ""
	VerdictReleased       Verdict = "released"
	VerdictRevoked        Verdict = "revoked"
	VerdictOtherCluster   Verdict = "bound_to_other_cluster"
	VerdictKeyReplaced    Verdict = "key_replaced"
	VerdictExpired        Verdict = "expired"
	VerdictUnknownLicense Verdict = "unknown_license"
	// VerdictOtherAccount: another account registered this cluster.
	VerdictOtherAccount Verdict = "cluster_registered_elsewhere"
)

// Inputs are everything Evaluate needs; it performs no I/O.
type Inputs struct {
	// Verifier defaults to DefaultVerifier when nil.
	Verifier  *Verifier
	KeyString string
	Lease     string
	Binding   Binding
	Now       time.Time
	Clock     ClockGuard
	// Refusal is the refusal in force; its zero value is none.
	Refusal RefusalRecord
}

// Status is the result of Evaluate.
type Status struct {
	State State
	Plan  string
	LID   string // masked
	// ExpiresAt is the end of the license as the server last stated it.
	ExpiresAt time.Time
	// GraceUntil is when kwatch stops if the lease is never renewed.
	GraceUntil time.Time
	// LeaseEnds is the end of the lease itself, before the grace.
	LeaseEnds time.Time
	// RenewedAt is when the server issued the current lease.
	RenewedAt time.Time
	// FreeEnds is when the free period ends; zero while no end is set.
	FreeEnds time.Time
	// Verdict and StopsAt are set in StateEnding and StateRefused.
	Verdict Verdict
	StopsAt time.Time
	Reason  string
	// At is the time the decision was made for: the licensing clock, not
	// a wall clock that jumped.
	At time.Time
	// RateLimitedUntil is set while the license server's rate limit
	// holds the next check back; zero otherwise.
	RateLimitedUntil time.Time
}

// MaskLID shows only "lic_…" and the last four characters of a license id.
func MaskLID(lid string) string {
	const prefix = "lic_…"
	if len(lid) <= 4 {
		return prefix
	}
	return prefix + lid[len(lid)-4:]
}

// Evaluate computes the licensing status. Time is taken as the later of Now
// and the clock guard's high-water mark, so rolling the clock back cannot
// extend a license.
//
// The dates inside the key and the license (exp, lic_exp) are shown but
// decide nothing: the server may have extended the license since, and the
// lease with its grace is the one end a cluster without contact has.
func Evaluate(in Inputs) Status {
	if in.KeyString == "" {
		return Status{State: StateNoKey, Reason: "no license key",
			At: in.Now}
	}
	v := in.Verifier
	if v == nil {
		v = DefaultVerifier()
	}
	eff := in.Clock.Effective(in.Now)

	key, err := v.VerifyKey(in.KeyString, eff)
	if err != nil && !errors.Is(err, ErrExpired) {
		return Status{State: StateInvalid, Reason: err.Error(), At: eff}
	}
	want := in.Binding
	want.LID = key.LID
	lease, leaseErr := v.leaseForCluster(in.Lease, want, eff)
	st := Status{Plan: key.Plan, LID: MaskLID(key.LID),
		ExpiresAt: key.ExpiresAt(), At: eff}
	if leaseErr == nil || errors.Is(leaseErr, ErrLeaseExpired) {
		lease.describe(&st)
	}
	if r := in.Refusal; r.Verdict != VerdictNone {
		st.State, st.Verdict, st.StopsAt = StateRefused, r.Verdict, r.Until
		st.Reason = "refused by the license server: " + string(r.Verdict)
		if eff.Before(r.Until) {
			st.State = StateEnding
		}
		return st
	}
	return evaluateLease(in, lease, leaseErr, st)
}

// describe copies the lease's dates into st.
func (l Lease) describe(st *Status) {
	if end := l.LicenseEnd(); !end.IsZero() {
		st.ExpiresAt = end
	}
	st.LeaseEnds, st.GraceUntil = l.ExpiresAt(), l.GraceUntil()
	st.RenewedAt = time.Unix(l.Iat, 0).UTC()
	if l.FreeEnds > 0 {
		st.FreeEnds = time.Unix(l.FreeEnds, 0).UTC()
	}
}

func evaluateLease(in Inputs, lease Lease, err error, st Status) Status {
	switch {
	case errors.Is(err, ErrLeaseExpired):
		st.State, st.Reason = StateExpired, err.Error()
	case err != nil:
		// No lease, or one for another cluster (a restored backup): the
		// server decides, and kwatch waits for its answer.
		st.State, st.Reason = StatePending, "awaiting activation"
	case lease.InGrace:
		st.State, st.Reason = StateGrace, "lease expired; renew soon"
	case in.Clock.RolledBack(in.Now):
		st.State, st.Reason = StateGrace, "system clock moved backwards"
	default:
		st.State = StateActive
	}
	return st
}

var errNoLease = errors.New("license: no lease")

// leaseForCluster verifies a lease for the decision to monitor. Unlike
// VerifyLease it accepts a lease issued to another instance key of the
// same cluster: a reinstall, or an unreadable instance Secret, must not
// stop a cluster while the server cannot be reached. Such a lease is not
// renewed; the manager activates again (see Manager.sync).
func (v *Verifier) leaseForCluster(
	s string, want Binding, now time.Time,
) (Lease, error) {
	if s == "" {
		return Lease{}, errNoLease
	}
	l, ok := v.signedLease(s)
	if !ok {
		return Lease{}, ErrBadSignature
	}
	want.InstancePub = l.InstancePub
	if !l.matches(want) {
		return Lease{}, ErrBindingMismatch
	}
	return checkLeaseWindow(l, now)
}
