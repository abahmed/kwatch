package license

import (
	"strings"
	"testing"
	"time"
)

func TestEvaluateEndIsLaterOfKeyAndLicExp(t *testing.T) {
	v, priv := testEnv()
	b := testBinding()
	keyExp := testNow.Add(90 * 24 * time.Hour)
	l := testLease(b, testNow.Add(24*time.Hour))
	l.LicExp = keyExp.Add(100 * 24 * time.Hour).Unix()
	st := Evaluate(Inputs{Verifier: v, KeyString: SignKey(testKey(keyExp), priv),
		Lease: SignLease(l, priv), Binding: b, Now: testNow})
	if !st.ExpiresAt.Equal(time.Unix(l.LicExp, 0)) {
		t.Fatalf("ExpiresAt = %v, want lic_exp", st.ExpiresAt)
	}
}

// The lease alone ends a cluster without contact: a license end inside a
// valid lease is shown and stops nothing.
func TestEvaluateLicenseEndIsShownAndStopsNothing(t *testing.T) {
	v, priv := testEnv()
	b := testBinding()
	l := testLease(b, testNow.Add(24*time.Hour))
	l.LicExp = testNow.Add(time.Hour).Unix()
	l.FreeEnds = l.LicExp
	st := Evaluate(Inputs{Verifier: v, Binding: b,
		KeyString: SignKey(testKey(testNow.Add(time.Hour)), priv),
		Lease:     SignLease(l, priv), Now: testNow.Add(2 * time.Hour)})
	if st.State != StateActive || !st.ExpiresAt.Equal(time.Unix(l.LicExp, 0)) ||
		!st.FreeEnds.Equal(time.Unix(l.FreeEnds, 0)) {
		t.Fatalf("status = %+v", st)
	}
}

func TestEvaluateStatusFields(t *testing.T) {
	v, priv := testEnv()
	b := testBinding()
	keyExp := testNow.Add(90 * 24 * time.Hour)
	leaseExp := testNow.Add(24 * time.Hour)
	l := testLease(b, leaseExp)
	l.LicExp = keyExp.Unix()
	st := Evaluate(Inputs{
		Verifier:  v,
		KeyString: SignKey(testKey(keyExp), priv),
		Lease:     SignLease(l, priv),
		Binding:   b,
		Now:       testNow,
	})
	if st.State != StateActive || st.LID != "lic_…1234" ||
		strings.Contains(st.LID, "abcdef") {
		t.Fatalf("status = %+v", st)
	}
	if !st.ExpiresAt.Equal(keyExp) || !st.GraceUntil.Equal(leaseExp.Add(Grace)) {
		t.Fatalf("times = %v %v", st.ExpiresAt, st.GraceUntil)
	}
}
