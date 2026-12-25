package replica

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// forwardTo runs a primary that answers with handler and returns a
// standby's listener in front of it.
func forwardTo(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	ca := newCA(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, listener, identityOf(t, ca), nil,
			WebSession(func(service string) http.Handler {
				if service != "dashboard" {
					return nil
				}
				return handler
			}))
	}()
	address := listener.Addr().String()
	id := identityOf(t, ca)
	mux := http.NewServeMux()
	mux.Handle("/", Forward(id, func() string { return address },
		"dashboard"))
	mux.Handle("/other", Forward(id, func() string { return address },
		"other"))
	mux.Handle("/gone", Forward(id, func() string { return "" },
		"dashboard"))
	standby := httptest.NewServer(mux)
	t.Cleanup(func() {
		standby.Close()
		cancel()
		assert.NoError(t, <-done)
	})
	return standby
}

func TestForwardKeepsTheClientAndItsProxy(t *testing.T) {
	seen := make(chan *http.Request, 1)
	standby := forwardTo(t, http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			seen <- r
			w.WriteHeader(http.StatusTeapot)
		}))
	request, err := http.NewRequest(http.MethodPost, standby.URL+"/login",
		http.NoBody)
	require.NoError(t, err)
	request.Host = "kwatch.example.com"
	request.Header.Set("X-Forwarded-For", "203.0.113.7")
	request.Header.Set("X-Forwarded-Proto", "https")
	request.Header.Set(headerClient, "198.51.100.1:1")
	request.Header.Set(headerSecure, "1")

	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())

	got := <-seen
	assert.Equal(t, http.StatusTeapot, response.StatusCode)
	host, _, err := net.SplitHostPort(got.RemoteAddr)
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1", host, "a client cannot name another one")
	assert.Nil(t, got.TLS, "a client cannot claim https")
	assert.Equal(t, "kwatch.example.com", got.Host)
	assert.Equal(t, "203.0.113.7", got.Header.Get("X-Forwarded-For"))
	assert.Equal(t, "https", got.Header.Get("X-Forwarded-Proto"))
	assert.Empty(t, got.Header.Get(headerClient))
}

func TestForwardAnswersWhenNobodyElseDoes(t *testing.T) {
	standby := forwardTo(t, http.NotFoundHandler())
	for _, path := range []string{"/other", "/gone"} {
		response, err := http.Get(standby.URL + path)
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())
		assert.Equal(t, http.StatusServiceUnavailable,
			response.StatusCode, path)
	}
}

// A live page stays open past the standby's own write limit.
func TestForwardKeepsALiveStreamOpen(t *testing.T) {
	next := make(chan struct{})
	primary := http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			for range 2 {
				_, _ = io.WriteString(w, "data: x\n")
				w.(http.Flusher).Flush()
				<-next
			}
		})
	standby := forwardTo(t, primary)
	short := httptest.NewUnstartedServer(standby.Config.Handler)
	short.Config.WriteTimeout = 200 * time.Millisecond
	short.Start()
	t.Cleanup(short.Close)

	response, err := http.Get(short.URL + "/api/events")
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	lines := bufio.NewScanner(response.Body)
	require.True(t, lines.Scan())
	time.Sleep(2 * short.Config.WriteTimeout)
	next <- struct{}{}
	require.True(t, lines.Scan(), "the stream was cut: %v", lines.Err())
	assert.Equal(t, "data: x", lines.Text())
	close(next)
}
