package alertmanager

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/abahmed/kwatch/internal/certreload"
)

// shutdownGrace bounds how long Serve waits for requests to finish.
const shutdownGrace = 5 * time.Second

// Server is the receiver's own listener. It serves nothing else.
type Server struct {
	addr     string
	handler  http.Handler
	certFile string
	keyFile  string
}

// NewServer builds a server for port. certFile and keyFile are both set
// or both empty.
func NewServer(port int, h http.Handler, certFile, keyFile string) *Server {
	return &Server{addr: ":" + strconv.Itoa(port), handler: h,
		certFile: certFile, keyFile: keyFile}
}

// Serve listens until ctx ends, then shuts down within shutdownGrace.
// It returns nil after a clean stop.
func (s *Server) Serve(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	return s.ServeOn(ctx, ln)
}

// ServeOn serves on ln, for tests that pick their own port.
func (s *Server) ServeOn(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{Handler: s.handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second}
	if s.certFile != "" {
		certs := certreload.New(s.certFile, s.keyFile)
		if _, err := certs.Get(nil); err != nil {
			_ = ln.Close()
			return err
		}
		srv.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12,
			GetCertificate: certs.Get}
	}
	done := make(chan error, 1)
	go func() {
		if s.certFile != "" {
			done <- srv.ServeTLS(ln, "", "")
			return
		}
		done <- srv.Serve(ln)
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	stop, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	err := srv.Shutdown(stop)
	if serveErr := <-done; serveErr != nil &&
		!errors.Is(serveErr, http.ErrServerClosed) {
		return serveErr
	}
	return err
}
