package replica

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httputil"
	"sync"
	"time"

	"k8s.io/klog/v2"
)

// What a standby says of a request it passes on. Only another replica can
// reach the primary's side, and it always sets them itself.
const (
	headerService = "Kwatch-Replica-Service"
	headerClient  = "Kwatch-Replica-Client"
	headerSecure  = "Kwatch-Replica-Secure"
)

// forwarded are the headers of a proxy in front of kwatch. They reach the
// primary as they came: it decides whether that proxy is trusted.
var forwarded = []string{
	"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto",
}

// WebSession answers the requests standbys pass on. handler returns what
// serves the named service, or nil when nothing does.
func WebSession(handler func(service string) http.Handler) Session {
	server := &http.Server{
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		Handler: http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				next := handler(r.Header.Get(headerService))
				if next == nil {
					unavailable(w)
					return
				}
				asReceived(r)
				next.ServeHTTP(w, r)
			}),
	}
	return func(ctx context.Context, conn net.Conn) error {
		one := &oneConn{Conn: conn, closed: make(chan struct{})}
		stop := context.AfterFunc(ctx, func() { _ = one.Close() })
		defer stop()
		_ = server.Serve(&oneListener{conn: one}) // ends with the conn
		return nil
	}
}

// asReceived makes r look as it did to the standby, so limits, logs and
// the https rules see the real client.
func asReceived(r *http.Request) {
	r.RemoteAddr = r.Header.Get(headerClient)
	r.TLS = nil
	if r.Header.Get(headerSecure) != "" {
		r.TLS = &tls.ConnectionState{HandshakeComplete: true}
	}
	for _, name := range []string{
		headerService, headerClient, headerSecure} {
		r.Header.Del(name)
	}
}

// Forward passes every request on to service at the primary.
func Forward(
	id *Identity, primary func() string, service string,
) http.Handler {
	proxy := &httputil.ReverseProxy{
		Transport: &http.Transport{
			DialContext: func(
				ctx context.Context, _, address string,
			) (net.Conn, error) {
				return id.dial(ctx, address, protocolWeb)
			},
			MaxConnsPerHost:       maxSessions / 4,
			IdleConnTimeout:       30 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
		},
		Rewrite: func(r *httputil.ProxyRequest) {
			r.Out.URL.Scheme, r.Out.URL.Host = "http", primary()
			r.Out.Host = r.In.Host
			for _, name := range forwarded {
				if values, ok := r.In.Header[name]; ok {
					r.Out.Header[name] = values
				}
			}
			r.Out.Header.Set(headerService, service)
			r.Out.Header.Set(headerClient, r.In.RemoteAddr)
			r.Out.Header.Del(headerSecure)
			if r.In.TLS != nil {
				r.Out.Header.Set(headerSecure, "1")
			}
		},
		ErrorHandler: func(
			w http.ResponseWriter, _ *http.Request, err error,
		) {
			klog.V(1).InfoS("request not passed on to the primary",
				"component", "replica", "service", service,
				"reason", err.Error())
			unavailable(w)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxy.ServeHTTP(streamWriter{w}, r)
	})
}

// streamWriter lifts this listener's time limits from a live stream; the
// primary bounds its writes.
type streamWriter struct{ http.ResponseWriter }

func (w streamWriter) WriteHeader(code int) {
	if w.Header().Get("Content-Type") == "text/event-stream" {
		control := http.NewResponseController(w.ResponseWriter)
		_ = control.SetReadDeadline(time.Time{})
		_ = control.SetWriteDeadline(time.Time{})
	}
	w.ResponseWriter.WriteHeader(code)
}

// Unwrap lets the proxy flush through to the connection.
func (w streamWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func unavailable(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "5")
	http.Error(w, "kwatch is switching to another replica",
		http.StatusServiceUnavailable)
}

// oneConn tells when it was closed.
type oneConn struct {
	net.Conn
	once   sync.Once
	closed chan struct{}
}

func (c *oneConn) Close() error {
	defer c.once.Do(func() { close(c.closed) })
	return c.Conn.Close()
}

// oneListener hands out one connection, then waits for its end.
type oneListener struct {
	conn  *oneConn
	given bool
}

func (l *oneListener) Accept() (net.Conn, error) {
	if !l.given {
		l.given = true
		return l.conn, nil
	}
	<-l.conn.closed
	return nil, net.ErrClosed
}

func (l *oneListener) Close() error   { return nil }
func (l *oneListener) Addr() net.Addr { return l.conn.LocalAddr() }
