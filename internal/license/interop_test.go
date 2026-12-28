package license

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"
)

// Vectors are produced by the license Worker (kwatch-api, scripts/vectors.ts)
// with a fixed test seed; this proves the Worker's tokens verify here.
type workerVectors struct {
	KID       string `json:"kid"`
	PublicKey string `json:"public_key"`
	Now       int64  `json:"now"`
	Key       struct {
		Token string `json:"token"`
		LID   string `json:"lid"`
		Plan  string `json:"plan"`
		Exp   int64  `json:"exp"`
	} `json:"key"`
	Lease struct {
		Token   string `json:"token"`
		Exp     int64  `json:"exp"`
		Binding struct {
			LID           string `json:"lid"`
			ClusterUUID   string `json:"cluster_uuid"`
			KubeSystemUID string `json:"kube_system_uid"`
			ClusterProof  string `json:"cluster_proof"`
			InstancePub   string `json:"instance_pub"`
		} `json:"binding"`
	} `json:"lease"`
	LeaseFreeEnds struct {
		Token    string `json:"token"`
		Exp      int64  `json:"exp"`
		FreeEnds int64  `json:"free_ends"`
	} `json:"lease_free_ends"`
	Refusal struct {
		Token       string  `json:"token"`
		LID         string  `json:"lid"`
		ClusterUUID string  `json:"cluster_uuid"`
		Nonce       string  `json:"nonce"`
		Verdict     Verdict `json:"verdict"`
	} `json:"refusal"`
}

// interopFixture is the verifier, clock and binding the subtests share.
type interopFixture struct {
	vec  workerVectors
	v    *Verifier
	now  time.Time
	want Binding
}

func loadInterop(t *testing.T) interopFixture {
	t.Helper()
	raw, err := os.ReadFile("testdata/worker_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var vec workerVectors
	if err := json.Unmarshal(raw, &vec); err != nil {
		t.Fatal(err)
	}
	pub, err := base64.RawURLEncoding.DecodeString(vec.PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		t.Fatalf("bad public key: %v", err)
	}
	b := vec.Lease.Binding
	return interopFixture{
		vec: vec,
		v:   NewVerifier(map[string]ed25519.PublicKey{vec.KID: pub}),
		now: time.Unix(vec.Now, 0).UTC(),
		want: Binding{
			LID: b.LID, ClusterUUID: b.ClusterUUID,
			ClusterProof: b.ClusterProof, InstancePub: b.InstancePub,
		},
	}
}

func TestWorkerInterop(t *testing.T) {
	f := loadInterop(t)
	t.Run("key", f.checkKey)
	t.Run("cluster proof", f.checkClusterProof)
	t.Run("lease", f.checkLease)
	t.Run("grace and expiry", f.checkGraceAndExpiry)
	t.Run("wrong binding", f.checkWrongBinding)
	t.Run("evaluate", f.checkEvaluate)
	t.Run("free ends", f.checkFreeEnds)
	t.Run("refusal", f.checkRefusal)
}

func (f interopFixture) checkFreeEnds(t *testing.T) {
	vec := f.vec.LeaseFreeEnds
	lease, err := f.v.VerifyLease(vec.Token, f.want, f.now)
	if err != nil || lease.Exp != vec.Exp ||
		lease.FreeEnds != vec.FreeEnds {
		t.Fatalf("lease = %+v, err = %v", lease, err)
	}
	lease, err = f.v.VerifyLease(f.vec.Lease.Token, f.want, f.now)
	if err != nil || lease.FreeEnds != 0 {
		t.Fatalf("no claim must read as no date: %+v, %v", lease, err)
	}
}

func (f interopFixture) checkRefusal(t *testing.T) {
	vec := f.vec.Refusal
	got, err := f.v.VerifyRefusal(
		vec.Token, vec.LID, vec.ClusterUUID, vec.Nonce)
	if err != nil || got != vec.Verdict {
		t.Fatalf("verdict = %q, err = %v", got, err)
	}
	if _, err := f.v.VerifyRefusal(
		vec.Token, vec.LID, vec.ClusterUUID, "another"); err == nil {
		t.Fatal("a refusal for another request was accepted")
	}
}

func (f interopFixture) checkKey(t *testing.T) {
	vec := f.vec
	key, err := f.v.VerifyKey(vec.Key.Token, f.now)
	if err != nil {
		t.Fatalf("VerifyKey: %v", err)
	}
	if key.LID != vec.Key.LID || key.Plan != vec.Key.Plan ||
		key.Exp != vec.Key.Exp {
		t.Errorf("key fields mismatch: %+v", key)
	}
	_, err = f.v.VerifyKey(vec.Key.Token, time.Unix(vec.Key.Exp, 0))
	if !errors.Is(err, ErrExpired) {
		t.Errorf("key at exp: want ErrExpired, got %v", err)
	}
}

func (f interopFixture) checkClusterProof(t *testing.T) {
	b := f.vec.Lease.Binding
	if got := ClusterProof(b.KubeSystemUID, b.LID); got != b.ClusterProof {
		t.Errorf("cluster proof: Go %s != Worker %s", got, b.ClusterProof)
	}
}

func (f interopFixture) checkLease(t *testing.T) {
	vec := f.vec
	lease, err := f.v.VerifyLease(vec.Lease.Token, f.want, f.now)
	if err != nil {
		t.Fatalf("VerifyLease: %v", err)
	}
	if lease.InGrace || lease.Exp != vec.Lease.Exp ||
		lease.SrvTime != vec.Now || lease.Plan != PlanPro {
		t.Errorf("lease fields mismatch: %+v", lease)
	}
	// While kwatch is free a lease runs to the end of the license, at
	// most 90 days.
	ttl := time.Duration(lease.Exp-lease.Iat) * time.Second
	if ttl < 24*time.Hour || ttl > 90*24*time.Hour {
		t.Errorf("lease ttl %v is outside 1d..90d", ttl)
	}
	if lease.LicExp != vec.Key.Exp {
		t.Errorf("lic_exp mismatch")
	}
}

func (f interopFixture) checkGraceAndExpiry(t *testing.T) {
	vec := f.vec
	l, err := f.v.VerifyLease(
		vec.Lease.Token, f.want, time.Unix(vec.Lease.Exp+60, 0))
	if err != nil || !l.InGrace {
		t.Errorf("expected grace, got %v %+v", err, l)
	}
	_, err = f.v.VerifyLease(vec.Lease.Token, f.want,
		time.Unix(vec.Lease.Exp, 0).Add(Grace))
	if !errors.Is(err, ErrLeaseExpired) {
		t.Errorf("want ErrLeaseExpired, got %v", err)
	}
}

func (f interopFixture) checkWrongBinding(t *testing.T) {
	bad := f.want
	bad.InstancePub = "AAAA"
	_, err := f.v.VerifyLease(f.vec.Lease.Token, bad, f.now)
	if !errors.Is(err, ErrBindingMismatch) {
		t.Errorf("want ErrBindingMismatch, got %v", err)
	}
}

func (f interopFixture) checkEvaluate(t *testing.T) {
	st := Evaluate(Inputs{
		Verifier: f.v, KeyString: f.vec.Key.Token,
		Lease: f.vec.Lease.Token, Binding: f.want, Now: f.now,
	})
	if st.State != StateActive {
		t.Errorf("Evaluate state = %s (%s)", st.State, st.Reason)
	}
}
