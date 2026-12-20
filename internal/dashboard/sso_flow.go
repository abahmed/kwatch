package dashboard

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

// flowCookie names the cookie that carries a sign-in in progress.
const flowCookie = "kwatch_oidc_flow"

// flowLifetime is how long a person has to sign in at the provider.
const flowLifetime = 10 * time.Minute

// oidcFlow is a sign-in in progress: the state echoed back by the
// provider, the nonce the ID token must carry, the PKCE verifier and
// where to go afterwards. It lives only in the browser's cookie, signed
// so it cannot be changed, and is used once.
type oidcFlow struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	Next     string `json:"x"`
	Expires  int64  `json:"e"`
}

func newOIDCFlow(next string, now time.Time) (oidcFlow, error) {
	state, err := randomToken()
	if err != nil {
		return oidcFlow{}, err
	}
	nonce, err := randomToken()
	if err != nil {
		return oidcFlow{}, err
	}
	return oidcFlow{State: state, Nonce: nonce,
		Verifier: oauth2.GenerateVerifier(), Next: next,
		Expires: now.Add(flowLifetime).Unix()}, nil
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// flowDomain keeps a flow signature from being a session signature.
const flowDomain = "kwatch-oidc-flow|"

func (a *Auth) signFlow(payload []byte) []byte {
	return a.sessions.sign(append([]byte(flowDomain), payload...))
}

// flowCookie builds the cookie. SameSite=Lax, not Strict: the provider
// sends the browser back from another site, and a Strict cookie is not
// sent on that request.
func (a *Auth) flowCookie(f oidcFlow) *http.Cookie {
	payload, _ := json.Marshal(f)
	enc := base64.RawURLEncoding
	return &http.Cookie{
		Name: flowCookie, Path: oidcCallbackPath,
		Value: enc.EncodeToString(payload) + "." +
			enc.EncodeToString(a.signFlow(payload)),
		MaxAge: int(flowLifetime.Seconds()), HttpOnly: true,
		Secure: a.cookieSecure(), SameSite: http.SameSiteLaxMode,
	}
}

// clearFlow ends the flow cookie.
func (a *Auth) clearFlow() *http.Cookie {
	return &http.Cookie{Name: flowCookie, Path: oidcCallbackPath,
		MaxAge: -1, HttpOnly: true, Secure: a.cookieSecure(),
		SameSite: http.SameSiteLaxMode}
}

// readFlow returns the flow of r's cookie when its signature holds and
// it has not expired.
func (a *Auth) readFlow(r *http.Request) (oidcFlow, bool) {
	c, err := r.Cookie(flowCookie)
	if err != nil {
		return oidcFlow{}, false
	}
	rawPayload, rawSig, ok := strings.Cut(c.Value, ".")
	enc := base64.RawURLEncoding
	payload, err1 := enc.DecodeString(rawPayload)
	sig, err2 := enc.DecodeString(rawSig)
	if !ok || err1 != nil || err2 != nil ||
		!hmac.Equal(sig, a.signFlow(payload)) {
		return oidcFlow{}, false
	}
	var f oidcFlow
	if json.Unmarshal(payload, &f) != nil ||
		!a.sso.now.Now().Before(time.Unix(f.Expires, 0)) ||
		f.State == "" || f.Nonce == "" || f.Verifier == "" {
		return oidcFlow{}, false
	}
	return f, true
}

// sameSecret compares two secrets in constant time, whatever their
// lengths: it compares their SHA-256 digests, which are equally long.
func sameSecret(a, b string) bool {
	da, db := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(da[:], db[:]) == 1
}
