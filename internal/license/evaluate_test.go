package license

import (
	"testing"
	"time"
)

func TestEvaluate(t *testing.T) {
	v, priv := testEnv()
	b := testBinding()
	keyExp := testNow.Add(90 * 24 * time.Hour)
	key := SignKey(testKey(keyExp), priv)
	leaseExp := testNow.Add(24 * time.Hour)
	lease := SignLease(testLease(b, leaseExp), priv)
	wrongBind := b
	wrongBind.ClusterProof = ClusterProof("other", b.LID)
	expiredKey := SignKey(testKey(testNow.Add(-time.Hour)), priv)
	noExt := testLease(b, leaseExp)
	noExt.LicExp = testNow.Add(-time.Hour).Unix()
	future := testLease(b, leaseExp)
	future.Nbf = testNow.Add(time.Hour).Unix()

	base := Inputs{Verifier: v, KeyString: key, Lease: lease,
		Binding: b, Now: testNow}
	with := func(f func(*Inputs)) Inputs { in := base; f(&in); return in }

	tests := []struct {
		name  string
		in    Inputs
		state State
		pro   bool
	}{
		{"no key", with(func(i *Inputs) { i.KeyString = "" }), StateNoKey, false},
		{"garbage key", with(func(i *Inputs) {
			i.KeyString = "nope"
		}), StateInvalid, false},
		{"forged key", with(func(i *Inputs) {
			_, o := testPair("attacker")
			i.KeyString = SignKey(testKey(keyExp), o)
		}), StateInvalid, false},
		{"expired key without a lease asks the server",
			with(func(i *Inputs) {
				i.KeyString, i.Lease = expiredKey, ""
			}), StatePending, false},
		{"the license end alone stops nothing", with(func(i *Inputs) {
			i.KeyString, i.Lease = expiredKey, SignLease(noExt, priv)
		}), StateActive, true},
		{"expired key extended by lease", with(func(i *Inputs) {
			i.KeyString = expiredKey
		}), StateActive, true},
		{"expired key extended, lease in grace", with(func(i *Inputs) {
			i.KeyString, i.Now = expiredKey, leaseExp.Add(time.Hour)
		}), StateGrace, true},
		{"expired key, lease past grace", with(func(i *Inputs) {
			i.KeyString, i.Now = expiredKey, leaseExp.Add(Grace)
		}), StateExpired, false},
		{"forged lease", with(func(i *Inputs) {
			_, o := testPair("attacker")
			i.Lease = SignLease(testLease(b, leaseExp), o)
		}), StatePending, false},
		{"refused inside the notice", with(func(i *Inputs) {
			i.Refusal = RefusalRecord{Verdict: VerdictRevoked,
				Until: testNow.Add(time.Minute)}
		}), StateEnding, true},
		{"refused, lease over, inside the notice", with(func(i *Inputs) {
			i.Now = leaseExp.Add(Grace)
			i.Refusal = RefusalRecord{Verdict: VerdictExpired,
				Until: leaseExp.Add(Grace + time.Minute)}
		}), StateEnding, true},
		{"refused, notice over", with(func(i *Inputs) {
			i.Refusal = RefusalRecord{Verdict: VerdictRevoked,
				Until: testNow}
		}), StateRefused, false},
		{"refused, clock set back into the notice", with(func(i *Inputs) {
			i.Clock = ClockGuard{MaxSeen: testNow.Add(time.Hour)}
			i.Refusal = RefusalRecord{Verdict: VerdictRevoked,
				Until: testNow.Add(time.Minute)}
		}), StateRefused, false},
		{"another instance key of this cluster", with(func(i *Inputs) {
			i.Binding.InstancePub = "bmV3"
		}), StateActive, true},
		{"no lease", with(func(i *Inputs) { i.Lease = "" }), StatePending, false},
		{"lease not yet valid", with(func(i *Inputs) {
			i.Lease = SignLease(future, priv)
		}), StatePending, false},
		{"lease wrong cluster", with(func(i *Inputs) {
			i.Binding = wrongBind
		}), StatePending, false},
		{"lease garbage", with(func(i *Inputs) {
			i.Lease = "KWL1-x.y"
		}), StatePending, false},
		{"lease for other license", with(func(i *Inputs) {
			ob := b
			ob.LID = "lic_other"
			i.Lease = SignLease(testLease(ob, leaseExp), priv)
		}), StatePending, false},
		{"active", base, StateActive, true},
		{"active with clock ahead guard", with(func(i *Inputs) {
			i.Clock = ClockGuard{MaxSeen: testNow.Add(-time.Hour)}
		}), StateActive, true},
		{"grace after lease exp", with(func(i *Inputs) {
			i.Now = leaseExp.Add(time.Hour)
		}), StateGrace, true},
		{"grace end", with(func(i *Inputs) {
			i.Now = leaseExp.Add(Grace)
		}), StateExpired, false},
		{"past grace", with(func(i *Inputs) {
			i.Now = leaseExp.Add(Grace + time.Hour)
		}), StateExpired, false},
		{"clock rolled back", with(func(i *Inputs) {
			i.Clock = ClockGuard{MaxSeen: testNow.Add(2 * time.Hour)}
		}), StateGrace, true},
		{"clock rolled back past grace", with(func(i *Inputs) {
			i.Now = testNow.Add(-72 * time.Hour)
			i.Clock = ClockGuard{MaxSeen: leaseExp.Add(Grace + time.Hour)}
		}), StateExpired, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := Evaluate(tt.in)
			if st.State != tt.state {
				t.Fatalf("state = %s (%s), want %s", st.State, st.Reason, tt.state)
			}
			if st.State.Watching() != tt.pro {
				t.Fatalf("ProEnabled = %v", !tt.pro)
			}
			if st.State != StateNoKey && st.State != StateInvalid &&
				st.Plan != PlanPro {
				t.Fatalf("plan = %q", st.Plan)
			}
		})
	}
}

func TestEvaluateNilVerifierUsesDefault(t *testing.T) {
	_, priv := testEnv()
	st := Evaluate(Inputs{
		KeyString: SignKey(testKey(testNow.Add(time.Hour)), priv),
		Now:       testNow,
	})
	if st.State != StateInvalid {
		t.Fatalf("state = %s", st.State)
	}
}
