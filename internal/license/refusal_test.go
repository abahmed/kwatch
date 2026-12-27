package license

import (
	"crypto/ed25519"
	"testing"
)

func testRefusal() Refusal {
	return Refusal{KID: "v1", LID: "lic_1", ClusterUUID: "uuid-1",
		Nonce: "n1", Verdict: VerdictRevoked, Iat: testNow.Unix(),
		SrvTime: testNow.Unix()}
}

func TestVerifyRefusalAcceptsOnlyThisRequest(t *testing.T) {
	v, priv := testEnv()
	_, other, _ := ed25519.GenerateKey(nil)
	edit := func(f func(*Refusal)) string {
		r := testRefusal()
		f(&r)
		return SignRefusal(r, priv)
	}
	good := edit(func(*Refusal) {})
	tests := []struct {
		name, token string
		want        Verdict
	}{
		{"signed for this request", good, VerdictRevoked},
		{"released", edit(func(r *Refusal) {
			r.Verdict = VerdictReleased
		}), VerdictReleased},
		{"another account's cluster", edit(func(r *Refusal) {
			r.Verdict = VerdictOtherAccount
		}), VerdictOtherAccount},
		{"absent", "", VerdictNone},
		{"not a token", "revoked", VerdictNone},
		{"another signer", SignRefusal(testRefusal(), other), VerdictNone},
		{"unknown kid", edit(func(r *Refusal) { r.KID = "v9" }),
			VerdictNone},
		{"another license", edit(func(r *Refusal) { r.LID = "lic_2" }),
			VerdictNone},
		{"another cluster", edit(func(r *Refusal) {
			r.ClusterUUID = "uuid-2"
		}), VerdictNone},
		{"replayed nonce", edit(func(r *Refusal) { r.Nonce = "n0" }),
			VerdictNone},
		{"unknown verdict", edit(func(r *Refusal) {
			r.Verdict = "paused"
		}), VerdictNone},
		{"no verdict", edit(func(r *Refusal) { r.Verdict = "" }),
			VerdictNone},
		{"cut off", good[:len(good)-4], VerdictNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := v.VerifyRefusal(tt.token, "lic_1", "uuid-1", "n1")
			if got != tt.want || (err == nil) != (tt.want != VerdictNone) {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
	if got, err := v.VerifyRefusal(good, "", "", ""); err == nil {
		t.Fatalf("an empty expectation matched: %q", got)
	}
}

// A lease is no refusal, and a refusal is no lease, although one key
// signs both.
func TestVerifyRefusalIsNotInterchangeableWithALease(t *testing.T) {
	v, priv := testEnv()
	token := SignRefusal(testRefusal(), priv)
	lease := leasePrefix + token[len(refusalPrefix):]
	if _, ok := v.signedLease(lease); ok {
		t.Fatal("a refusal passed as a lease")
	}
	if _, err := v.VerifyRefusal(lease, "lic_1", "uuid-1", "n1"); err == nil {
		t.Fatal("a lease prefix passed as a refusal")
	}
}

func TestBackupKeyIsTrustedOnlyWhenSupplied(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	if got := withBackupKey(trustedKeys, nil); len(got) != len(trustedKeys) {
		t.Fatalf("an empty slot added a key: %d keys", len(got))
	}
	keys := withBackupKey(trustedKeys, pub)
	if len(keys) != len(trustedKeys)+1 || len(trustedKeys) != 1 {
		t.Fatalf("keys = %d, trusted = %d", len(keys), len(trustedKeys))
	}
	r := testRefusal()
	r.KID = backupKID
	got, err := NewVerifier(keys).VerifyRefusal(
		SignRefusal(r, priv), "lic_1", "uuid-1", "n1")
	if err != nil || got != VerdictRevoked {
		t.Fatalf("backup key not trusted: %q, %v", got, err)
	}
}
