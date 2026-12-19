package observe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Limits on every read. They bound what one request can cost kwatch,
// whatever the backend answers.
const (
	// RequestTimeout bounds one request.
	RequestTimeout = 2 * time.Second
	// maxResponseBytes bounds a response body.
	maxResponseBytes = 1 << 20
	// maxTokenBytes bounds a token file.
	maxTokenBytes = 8 << 10
	// tenantHeader names the tenant of Mimir, Cortex and Loki.
	tenantHeader = "X-Scope-OrgID"
)

// Errors a read reports. Callers tell "needs configuration" apart from
// "nothing there".
var (
	// ErrAuth: the backend answered 401 or 403. It exists but needs a
	// token or a tenant kwatch was not given.
	ErrAuth = errors.New("backend requires authentication")
	// ErrTooLarge: the response exceeded the size cap.
	ErrTooLarge = errors.New("response too large")
	// ErrStatus: any other non-2xx answer.
	ErrStatus = errors.New("unexpected status")
)

// Endpoint is where a backend is and how to reach it.
type Endpoint struct {
	// URL is the base, such as http://prometheus.monitoring.svc:9090.
	URL string
	// Prefix is a path before the API, such as /prometheus for Mimir.
	Prefix string
	// Tenant is sent as X-Scope-OrgID when set.
	Tenant string
	// TokenFile is read on every request and sent as a bearer token.
	TokenFile string
}

// Client reads one backend.
type Client struct {
	ep   Endpoint
	http *http.Client
}

// NewClient returns a client for ep. A nil hc takes a default client
// that never follows a redirect.
func NewClient(ep Endpoint, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: RequestTimeout}
	}
	copied := *hc
	if copied.Timeout == 0 {
		copied.Timeout = RequestTimeout
	}
	copied.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &Client{ep: ep, http: &copied}
}

// Endpoint returns where the client reads.
func (c *Client) Endpoint() Endpoint { return c.ep }

// get reads path with query parameters and decodes the JSON body into
// out, which may be nil to ignore it.
func (c *Client) get(
	ctx context.Context, path string, params url.Values, out any,
) error {
	target, err := c.target(path, params)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	if err := c.authorize(req); err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, urlFree(err))
	}
	defer resp.Body.Close()
	if err := statusError(resp.StatusCode); err != nil {
		return err
	}
	return decodeBody(resp.Body, out)
}

// target joins base, prefix, path and query.
func (c *Client) target(path string, params url.Values) (string, error) {
	base, err := url.Parse(c.ep.URL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") ||
		base.Host == "" {
		return "", errors.New("endpoint is not an http(s) URL")
	}
	base.Path = strings.TrimRight(base.Path, "/") +
		"/" + strings.Trim(c.ep.Prefix, "/")
	base.Path = strings.TrimRight(base.Path, "/") + path
	base.User = nil
	base.RawQuery = params.Encode()
	return base.String(), nil
}

// authorize adds the tenant and the bearer token, when configured.
func (c *Client) authorize(req *http.Request) error {
	if c.ep.Tenant != "" {
		req.Header.Set(tenantHeader, c.ep.Tenant)
	}
	if c.ep.TokenFile == "" {
		return nil
	}
	token, err := readToken(c.ep.TokenFile)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	return nil
}

// readToken reads a bounded token file.
func readToken(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", errors.New("token file cannot be read")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxTokenBytes))
	if err != nil {
		return "", errors.New("token file cannot be read")
	}
	return strings.TrimSpace(string(raw)), nil
}

// statusError maps an HTTP status onto the package's errors.
func statusError(code int) error {
	switch {
	case code == http.StatusUnauthorized, code == http.StatusForbidden:
		return ErrAuth
	case code < 200 || code > 299:
		return fmt.Errorf("%w: %d", ErrStatus, code)
	}
	return nil
}

// decodeBody decodes at most maxResponseBytes of JSON.
func decodeBody(body io.Reader, out any) error {
	raw, err := io.ReadAll(io.LimitReader(body, maxResponseBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > maxResponseBytes {
		return ErrTooLarge
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// urlFree drops the URL from a transport error, which may carry query
// text, and keeps the cause.
func urlFree(err error) error {
	var uerr *url.Error
	if errors.As(err, &uerr) {
		return uerr.Err
	}
	return err
}
