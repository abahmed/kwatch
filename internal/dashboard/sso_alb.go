package dashboard

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/abahmed/kwatch/internal/clock"
)

// albVerifier checks the x-amzn-oidc-data assertion of an AWS
// Application Load Balancer. It differs from a standard JWT in two
// ways: the signature (ES256) is made over the token with its base64
// padding, which JWT libraries refuse, and the public key is one PEM
// file per key ID at a regional address instead of a JWKS. So it is
// checked here with the standard library: ES256 over the token as
// received (or without its padding), the signer (the load balancer ARN),
// the optional issuer, and the expiry.
type albVerifier struct {
	keyURL string
	signer string
	issuer string
	// clientID is the OIDC client the load balancer signs in for.
	clientID string
	now      clock.Clock
	client   *http.Client

	// flight lets one fetch per key ID run at a time, outside mu.
	flight flightGroup[*ecdsa.PublicKey]

	// mu guards the fields below and is never held during a fetch.
	mu     sync.Mutex
	keys   map[string]*ecdsa.PublicKey
	failed map[string]time.Time

	// slots holds one token per key fetch under way (at most
	// albMaxFetches); waiting counts the callers queued for a token.
	slots   chan struct{}
	waiting atomic.Int32
}

const (
	maxALBKeys    = 32
	albKeyBytes   = 8 << 10
	albKeyBackoff = 30 * time.Second
	// albMaxFetches bounds the key fetches under way at once, and
	// albMaxWaiting the callers queued behind them (more are refused at
	// once, unremembered, and ask again). A queue, not a rate limit: a
	// stream of made-up key IDs takes turns with a real new key instead
	// of keeping it from ever being fetched.
	albMaxFetches = 2
	albMaxWaiting = 32
	albSlotWait   = 5 * time.Second
	albFetchTime  = 5 * time.Second
)

// albKeyID is the shape of a key ID this verifier fetches: AWS names
// its keys with UUIDs, and the ID ends up in a URL.
var albKeyID = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}` +
	`-[0-9a-fA-F]{12}$`)

func newALBVerifier(o ProxyOptions, now clock.Clock) (*albVerifier, error) {
	if !strings.Contains(o.KeyURL, "{kid}") || o.Signer == "" {
		return nil, errors.New("keyURL needs {kid} and a signer")
	}
	if o.Audience == "" {
		return nil, errors.New("keyURL needs an audience (the OIDC " +
			"client ID): the signer alone does not tell the load " +
			"balancer's authenticate rules apart, nor does the issuer " +
			"when two rules share a provider")
	}
	return &albVerifier{
		keyURL: o.KeyURL, signer: o.Signer, issuer: o.Issuer,
		clientID: o.Audience, now: now,
		client: &http.Client{Timeout: albFetchTime},
		keys:   make(map[string]*ecdsa.PublicKey),
		failed: make(map[string]time.Time),
		slots:  make(chan struct{}, albMaxFetches),
	}, nil
}

// albHeader is the part of the token header that is checked.
type albHeader struct {
	Alg    string `json:"alg"`
	Kid    string `json:"kid"`
	Signer string `json:"signer"`
	Iss    string `json:"iss"`
	Client string `json:"client"`
}

func (v *albVerifier) verify(
	ctx context.Context, raw string,
) (map[string]any, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return nil, errors.New("not a compact token")
	}
	var head albHeader
	if err := decodePart(parts[0], &head); err != nil {
		return nil, fmt.Errorf("header: %w", err)
	}
	if head.Alg != "ES256" || head.Signer != v.signer {
		return nil, errors.New("not signed by the expected load " +
			"balancer with ES256")
	}
	key, err := v.key(ctx, head.Kid)
	if err != nil {
		return nil, err
	}
	if err := verifyES256(key, parts); err != nil {
		return nil, err
	}
	var claims map[string]any
	if err := decodePart(parts[1], &claims); err != nil {
		return nil, fmt.Errorf("payload: %w", err)
	}
	return claims, v.checkClaims(head, claims)
}

// checkClaims requires an unexpired token of the configured issuer and
// client. The load balancer states both in its own (signed) header; an
// issuer it left out is read from the claims.
func (v *albVerifier) checkClaims(
	head albHeader, claims map[string]any,
) error {
	exp, ok := claims["exp"].(float64)
	if !ok || !v.now.Now().Before(time.Unix(int64(exp), 0)) {
		return errors.New("the token has expired")
	}
	iss := head.Iss
	if iss == "" {
		iss, _ = claims["iss"].(string)
	}
	if v.issuer != "" && iss != v.issuer {
		return errors.New("the token has another issuer")
	}
	if v.clientID != "" && head.Client != v.clientID {
		return errors.New("the token is for another client")
	}
	return nil
}

// decodePart decodes one base64url part, padded or not, as JSON.
func decodePart(part string, into any) error {
	b, err := base64.RawURLEncoding.DecodeString(
		strings.TrimRight(part, "="))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, into)
}

// verifyES256 checks the signature over "header.payload" as it was
// received and, failing that, without padding.
func verifyES256(key *ecdsa.PublicKey, parts []string) error {
	sig, err := base64.RawURLEncoding.DecodeString(
		strings.TrimRight(parts[2], "="))
	if err != nil || len(sig) != 64 {
		return errors.New("the signature is malformed")
	}
	r, s := new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])
	for _, input := range []string{
		parts[0] + "." + parts[1],
		strings.TrimRight(parts[0], "=") + "." +
			strings.TrimRight(parts[1], "="),
	} {
		sum := sha256.Sum256([]byte(input))
		if ecdsa.Verify(key, sum[:], r, s) {
			return nil
		}
	}
	return errors.New("the signature is wrong")
}

// key is the public key of a key ID, fetched once and kept. A key ID
// that could not be fetched is not tried again for albKeyBackoff.
// Callers asking for the same key ID share one fetch, and no lock is
// held while it runs, so a slow fetch never delays a key already known.
func (v *albVerifier) key(
	ctx context.Context, kid string,
) (*ecdsa.PublicKey, error) {
	if !albKeyID.MatchString(kid) {
		return nil, errors.New("the key ID is not a UUID")
	}
	if k, err := v.known(kid); k != nil || err != nil {
		return k, err
	}
	return v.flight.do(ctx, kid, func() (*ecdsa.PublicKey, error) {
		return v.load(kid)
	})
}

// known is the kept key of kid, or the refusal to try it again; both
// nil when kid has to be fetched.
func (v *albVerifier) known(kid string) (*ecdsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if k, ok := v.keys[kid]; ok {
		return k, nil
	}
	if at, ok := v.failed[kid]; ok && v.now.Now().Sub(at) < albKeyBackoff {
		return nil, errors.New("the key was not fetched a moment ago")
	}
	return nil, nil
}

// load fetches the key of kid, within the global fetch rate, and keeps
// the answer.
func (v *albVerifier) load(kid string) (*ecdsa.PublicKey, error) {
	if k, err := v.known(kid); k != nil || err != nil {
		return k, err
	}
	if !v.acquire() {
		return nil, errors.New("too many key fetches under way")
	}
	defer v.release()
	k, err := v.fetch(context.Background(), kid)
	v.mu.Lock()
	defer v.mu.Unlock()
	if err != nil {
		v.noteFailure(kid)
		return nil, err
	}
	if len(v.keys) >= maxALBKeys {
		v.keys = make(map[string]*ecdsa.PublicKey)
	}
	v.keys[kid] = k
	return k, nil
}

// maxALBFailed bounds the key IDs remembered as failed.
const maxALBFailed = 64

// noteFailure remembers that kid could not be fetched. Full, it drops
// the entries whose backoff ended and then the oldest one, so forged key
// IDs push out each other and never clear a real key's backoff at once.
// The caller holds v.mu.
func (v *albVerifier) noteFailure(kid string) {
	now := v.now.Now()
	if _, known := v.failed[kid]; !known && len(v.failed) >= maxALBFailed {
		oldest, oldestAt := "", now
		for id, at := range v.failed {
			if now.Sub(at) >= albKeyBackoff {
				delete(v.failed, id)
			} else if at.Before(oldestAt) || oldest == "" {
				oldest, oldestAt = id, at
			}
		}
		if len(v.failed) >= maxALBFailed {
			delete(v.failed, oldest)
		}
	}
	v.failed[kid] = now
}

// acquire takes one of the fetch slots, queueing for it for a while
// when they are all taken. It reports false at once when the queue is
// full or the wait ends.
func (v *albVerifier) acquire() bool {
	select {
	case v.slots <- struct{}{}:
		return true
	default:
	}
	if v.waiting.Add(1) > albMaxWaiting {
		v.waiting.Add(-1)
		return false
	}
	defer v.waiting.Add(-1)
	timer := time.NewTimer(albSlotWait)
	defer timer.Stop()
	select {
	case v.slots <- struct{}{}:
		return true
	case <-timer.C:
		return false
	}
}

func (v *albVerifier) release() { <-v.slots }

// fetch reads the PEM public key of kid.
func (v *albVerifier) fetch(
	ctx context.Context, kid string,
) (*ecdsa.PublicKey, error) {
	url := strings.ReplaceAll(v.keyURL, "{kid}", kid)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("key fetch: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("key fetch: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, albKeyBytes))
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(body)
	if block == nil {
		return nil, errors.New("key fetch: not a PEM file")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	ec, ok := pub.(*ecdsa.PublicKey)
	if err != nil || !ok || ec.Curve != elliptic.P256() {
		return nil, errors.New("key fetch: not a P-256 public key")
	}
	return ec, nil
}
