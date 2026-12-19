package observe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientSendsPrefixTenantAndToken(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			got = r
			w.Write([]byte(`{}`))
		}))
	defer srv.Close()
	token := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(token, []byte("s3cret\n"), 0o600))
	c := NewClient(Endpoint{URL: srv.URL + "/", Prefix: "prometheus",
		Tenant: "team-a", TokenFile: token}, nil)

	require.NoError(t, c.BuildInfo(context.Background()))

	assert.Equal(t, "/prometheus/api/v1/status/buildinfo", got.URL.Path)
	assert.Equal(t, "team-a", got.Header.Get("X-Scope-OrgID"))
	assert.Equal(t, "Bearer s3cret", got.Header.Get("Authorization"))
}

func TestClientMapsStatusesAndLimits(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    error
	}{
		{"unauthorized", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}, ErrAuth},
		{"forbidden", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}, ErrAuth},
		{"server error", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
		}, ErrStatus},
		{"huge body", func(w http.ResponseWriter, _ *http.Request) {
			w.Write([]byte(`{"x":"` +
				strings.Repeat("a", maxResponseBytes) + `"}`))
		}, ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(tt.handler)
			defer srv.Close()
			c := NewClient(Endpoint{URL: srv.URL}, nil)
			err := c.BuildInfo(context.Background())
			assert.ErrorIs(t, err, tt.want)
		})
	}
}

// A redirect is never followed, so a token goes only to the configured
// host.
func TestClientDoesNotFollowRedirects(t *testing.T) {
	hit := false
	other := httptest.NewServer(http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) { hit = true }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL, http.StatusFound)
		}))
	defer srv.Close()

	err := NewClient(Endpoint{URL: srv.URL}, nil).BuildInfo(
		context.Background())

	assert.ErrorIs(t, err, ErrStatus)
	assert.False(t, hit)
}

func TestClientRefusesOtherSchemes(t *testing.T) {
	for _, url := range []string{"ftp://x", "http://", "not a url", ""} {
		err := NewClient(Endpoint{URL: url}, nil).BuildInfo(
			context.Background())
		assert.Error(t, err, url)
	}
}

func TestClientReportsAMissingTokenFileWithoutItsPath(t *testing.T) {
	c := NewClient(Endpoint{URL: "http://x", TokenFile: "/no/such"}, nil)
	err := c.BuildInfo(context.Background())
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "/no/such")
}
