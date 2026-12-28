package license

import (
	"encoding/json"
	"errors"
	"slices"
)

// refusalPrefix starts a signed refusal: "KWR1-<payload>.<signature>",
// signed like a lease.
const refusalPrefix = "KWR1-"

// refusalVerdicts are the verdicts a signed refusal may carry. Any other
// value is no answer, so a newer server cannot stop an older kwatch with
// a word that kwatch does not know.
var refusalVerdicts = []Verdict{
	VerdictReleased, VerdictRevoked, VerdictOtherCluster,
	VerdictKeyReplaced, VerdictExpired, VerdictUnknownLicense,
	VerdictOtherAccount,
}

// errRefusalMismatch is a correctly signed refusal for another license,
// cluster or request.
var errRefusalMismatch = errors.New(
	"license: refusal does not match this request")

// Refusal is the signed payload of a refusal.
type Refusal struct {
	KID         string  `json:"kid"`
	LID         string  `json:"lid"`
	ClusterUUID string  `json:"cluster_uuid"`
	Nonce       string  `json:"nonce"`
	Verdict     Verdict `json:"verdict"`
	Iat         int64   `json:"iat"`
	SrvTime     int64   `json:"srv_time"`
}

// VerifyRefusal checks that token is a refusal signed by a trusted key
// for exactly this license, cluster and request. Only then may it change
// anything: an unsigned refusal can come from a proxy, and one with
// another nonce can be a replay from before the license was restored.
func (v *Verifier) VerifyRefusal(
	token, lid, clusterUUID, nonce string,
) (Verdict, error) {
	payload, sig, err := split(refusalPrefix, token)
	if err != nil {
		return VerdictNone, err
	}
	var r Refusal
	if err := json.Unmarshal(payload, &r); err != nil {
		return VerdictNone, malformed("bad payload json")
	}
	if err := v.check(r.KID, payload, sig); err != nil {
		return VerdictNone, err
	}
	if lid == "" || clusterUUID == "" || nonce == "" || r.LID != lid ||
		r.ClusterUUID != clusterUUID || r.Nonce != nonce {
		return VerdictNone, errRefusalMismatch
	}
	if !slices.Contains(refusalVerdicts, r.Verdict) {
		return VerdictNone, malformed("unknown verdict %q", r.Verdict)
	}
	return r.Verdict, nil
}
