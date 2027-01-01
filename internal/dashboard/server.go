package dashboard

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/mcp"
	"github.com/abahmed/kwatch/internal/status"
	"github.com/abahmed/kwatch/internal/version"
)

// incidentReader hands out the latest published view of the incidents
// (incident.View): every endpoint reads one, so the answers of one
// moment agree, and no read waits for the decision loop.
// incident.Manager satisfies it; nil until the loop first published.
type incidentReader interface {
	View() *incident.View
}

// statusSource builds the /api/status report.
type statusSource func() status.Report

// deliveryHealthSource returns per-channel delivery health.
type deliveryHealthSource func() []ChannelHealth

// deliveryTrailSource returns what became of an incident's messages,
// oldest first.
type deliveryTrailSource func(id string) []DeliveryAttempt

// Scope is the namespace scope /api/status reports. An empty Watched
// list means every namespace.
type Scope struct {
	Watched  []string
	Excluded []string
	// Allowed, when set, is the whole namespace scope, the namespace
	// label selector included: the releases are scoped by it. The two
	// lists alone know nothing of the selector.
	Allowed func(model inventory.Reader, namespace string) bool
}

// Self names kwatch's own workload, so the dashboard can show the
// command that reads kwatch's logs. Kind is its kubectl resource:
// statefulset, or deploy for an install made before the StatefulSet.
type Self struct {
	Namespace  string
	Deployment string
	Kind       string
}

// Options configure a dashboard server.
type Options struct {
	Port int
	// Token is the bearer token every /api call may carry; empty refuses
	// bearer access.
	Token string
	// Password is the shared sign-in password; empty refuses sign-in.
	Password string
	// TrustedProxies are the CIDRs or addresses of the proxies that
	// terminate TLS in front (Ingress, Gateway, Route, load balancer).
	// X-Forwarded-For and X-Forwarded-Proto count only from these
	// peers. With any entry, or with TLSCertFile, the dashboard is
	// shared: https only, a Secure cookie and HSTS.
	TrustedProxies []string
	// TLSCertFile and TLSKeyFile make kwatch serve TLS itself; the files
	// are read again when they change, so a renewed certificate is used
	// without a restart.
	TLSCertFile string
	TLSKeyFile  string
	// ChangeHistory shows what people changed around an incident on its
	// page (analysis.changes).
	ChangeHistory bool
	// MCP serves the read-only MCP endpoint at /mcp on this listener
	// (dashboard.mcp). It uses the dashboard's own sign-in.
	MCP   bool
	Scope Scope
	Self  Self
	// StateCapBytes is the size cap the state file's compactor keeps
	// the stored data under, for /api/kwatch; 0 when unknown.
	StateCapBytes int64
	// NodeName is the node kwatch runs on (the NODE_NAME variable), so
	// the kwatch page can say when it is a spot node; empty leaves the
	// notice out.
	NodeName string
	// ClusterNameSource is where the cluster name came from, for the
	// kwatch page (see SetClusterNameSource).
	ClusterNameSource string
	// SessionLifetime is how long a sign-in lasts; 0 keeps
	// sessionLifetime (12h).
	SessionLifetime time.Duration
	// SignInHelp is plain text the sign-in page shows above the link to
	// the docs on getting the password; empty shows the link alone.
	SignInHelp string
	// Auth adds single sign-on to the shared password (sso.go). The
	// zero value changes nothing.
	Auth AuthOptions
}

// sources holds what the running pipeline provides. The listener serves
// before the pipeline is up and after it stops, so every source may be
// missing; handlers answer 503 then. The zero value has none.
type sources struct {
	incidents atomic.Pointer[incidentReader]
	// alerts is the Alertmanager receiver (alerts.go).
	alerts atomic.Pointer[alertSource]
	status atomic.Pointer[statusSource]
	health atomic.Pointer[deliveryHealthSource]
	// model is the live inventory the incident page reads containers,
	// usage and changes from; trail is the delivery trail.
	model atomic.Pointer[inventory.HistoryReader]
	trail atomic.Pointer[deliveryTrailSource]
	// threads names the incidents with a saved thread (proven.go).
	threads atomic.Pointer[func() map[string]bool]
	// coverage is what kwatch watches (coverage.go).
	coverage atomic.Pointer[coverageSource]
	// usage is the kubelet usage history (detail_usage.go).
	usage atomic.Pointer[usageSource]
	// logs reads a container's log for the question box (ask_logs.go).
	logs atomic.Pointer[LiveLogs]
	// resources is kwatch's own use (kwatch_resources.go).
	resources atomic.Pointer[resourceSource]
	// releases is the release book (releases_run.go).
	releases atomic.Pointer[releaseBook]
	// self, failed and delivery are kwatch's view of itself, its failed
	// sends and what the pagers and channels hold (self_status.go).
	self     atomic.Pointer[selfSource]
	failed   atomic.Pointer[failedSource]
	delivery atomic.Pointer[deliveryDetailSource]
	// components is kwatch's failed optional parts (blind_spots.go).
	components atomic.Pointer[componentSource]
	// heartbeat is the heartbeat's state (kwatch_heartbeat.go).
	heartbeat atomic.Pointer[heartbeatSource]
	// push sends browser notifications (push_run.go).
	push atomic.Pointer[pusher]
	// gitOps is app.gitOpsLinks, the GitOps web page templates by tool
	// (source_links.go).
	gitOps atomic.Pointer[map[string]string]
	// lastScan is the Unix nanosecond time of the engine's latest loop
	// iteration; zero until the first.
	lastScan atomic.Int64
}

// Server serves the dashboard API and its web UI on its own listener.
type Server struct {
	server        *http.Server
	listener      net.Listener
	opts          Options
	now           clock.Clock
	auth          *Auth
	assets        *assets
	sources       sources
	texts         textCache
	whys          whyCache
	lines         whyCache
	schemes       schemeLog
	live          *liveHub
	forward       func() http.Handler // forward.go
	standbySource func() Standbys     // forward.go
	ask           questionBox         // ask.go
	started       bool
	stopped       bool
	stopErr       error
	lifecycleMu   sync.Mutex
}

// NewServer builds a dashboard server. now is the clock of sessions, the
// auth rate limiter and the scan-health check.
func NewServer(opts Options, now clock.Clock) *Server {
	return &Server{
		opts:   opts,
		now:    now,
		auth:   newServerAuth(opts, now),
		assets: mustAssets().withSignInHelp(opts.SignInHelp),
		live:   newLiveHub(),
	}
}

func newServerAuth(opts Options, now clock.Clock) *Auth {
	a := NewAuth(opts.Token, opts.Password, opts.shared(), now)
	if opts.SessionLifetime > 0 {
		a.sessions.lifetime = opts.SessionLifetime
	}
	trusted, errs := parseProxies(opts.TrustedProxies)
	for _, err := range errs {
		klog.ErrorS(err, "ignored", "component", "dashboard-server")
	}
	a.trusted = trusted
	a.setupSSO(opts.Auth, now)
	return a
}

// shared reports whether people reach the dashboard through a TLS
// front: a trusted proxy or kwatch's own TLS. Otherwise it is local,
// reached through a port-forward over plain http.
func (o Options) shared() bool {
	return len(o.TrustedProxies) > 0 || o.TLSCertFile != ""
}

// NoteScan records that the engine finished a loop iteration now.
func (s *Server) NoteScan() {
	s.sources.lastScan.Store(s.now.Now().UnixNano())
}

// SetIncidents sets the incident reader; nil removes it (503).
func (s *Server) SetIncidents(r incidentReader) {
	if r == nil {
		s.sources.incidents.Store(nil)
		return
	}
	s.sources.incidents.Store(&r)
}

// SetStatus sets the status source; nil removes it (503).
func (s *Server) SetStatus(src func() status.Report) {
	if src == nil {
		s.sources.status.Store(nil)
		return
	}
	v := statusSource(src)
	s.sources.status.Store(&v)
}

// SetDeliveryHealth sets the delivery health source; nil reports no
// channels.
func (s *Server) SetDeliveryHealth(src func() []ChannelHealth) {
	if src == nil {
		s.sources.health.Store(nil)
		return
	}
	v := deliveryHealthSource(src)
	s.sources.health.Store(&v)
}

// SetModel sets the inventory the incident page reads; nil removes it,
// and the page leaves out what only the inventory knows.
func (s *Server) SetModel(m inventory.HistoryReader) {
	if m == nil {
		s.sources.model.Store(nil)
		return
	}
	s.sources.model.Store(&m)
}

// Open creates the HTTP listener within ctx without starting a goroutine.
// The application supervisor owns the serving goroutine. It fails, and
// can be called again, when the port is taken or the TLS key pair cannot
// be read; a Serve that failed is opened again the same way. After Stop
// it always fails.
func (s *Server) Open(ctx context.Context) error {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.stopped {
		return fmt.Errorf("dashboard server cannot be restarted")
	}
	if s.started {
		return nil
	}
	if err := s.checkCertificate(); err != nil {
		return err
	}
	s.server = &http.Server{
		Addr:              ":" + strconv.Itoa(s.opts.Port),
		Handler:           s.forwarding(s.Handler()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	// Shutdown waits for idle connections; live streams never idle.
	s.server.RegisterOnShutdown(s.live.close)
	var listenConfig net.ListenConfig
	ln, err := listenConfig.Listen(ctx, "tcp", s.server.Addr)
	if err != nil {
		return err
	}
	s.listener = ln
	s.started = true
	return nil
}

// Serve runs the already-open listener.
func (s *Server) Serve(_ context.Context) error {
	s.lifecycleMu.Lock()
	server, listener := s.server, s.listener
	if server == nil || listener == nil || s.stopped {
		s.lifecycleMu.Unlock()
		return nil
	}
	s.lifecycleMu.Unlock()
	klog.InfoS("starting dashboard server", "port", s.opts.Port,
		"shared", s.opts.shared())
	if len(s.opts.TrustedProxies) == 0 {
		klog.InfoS("WARNING: dashboard.trustedProxies is empty: behind "+
			"an Ingress, Gateway or load balancer kwatch cannot see the "+
			"real client or the https the proxy ended, so all clients "+
			"share one sign-in failure limit; set it to the proxy's "+
			"address range", "component", "dashboard-server")
	}
	err := s.serve(server, listener)
	if err == nil || err == http.ErrServerClosed {
		return nil
	}
	s.failed(server, listener, err)
	klog.ErrorS(err, "dashboard server stopped",
		"component", "dashboard-server")
	return err
}

// Stop shuts the HTTP server down within ctx.
func (s *Server) Stop(ctx context.Context) error {
	s.lifecycleMu.Lock()
	if s.stopped {
		err := s.stopErr
		s.lifecycleMu.Unlock()
		return err
	}
	// Stopped even when no listener is open, so a retry of Open that is
	// still waiting (the application's restart loop) never opens one
	// after the stop.
	s.stopped = true
	if !s.started {
		s.stopErr = nil
		s.lifecycleMu.Unlock()
		return nil
	}
	server, listener := s.server, s.listener
	s.lifecycleMu.Unlock()
	err := server.Shutdown(ctx)
	_ = listener.Close()
	s.lifecycleMu.Lock()
	s.stopErr = err
	s.lifecycleMu.Unlock()
	return err
}

// Handler is the whole dashboard: security headers and the access log
// on every response; /api/* needs a session cookie or the bearer token;
// sign-in, sign-out and the web UI do not. Signed-in requests record
// the scheme their host was reached with (scheme.go).
func (s *Server) Handler() http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("/api/incidents", s.incidentsHandler)
	api.HandleFunc("/api/incidents/", s.incidentDetailHandler)
	api.HandleFunc("/api/me", s.auth.meHandler)
	api.HandleFunc("/api/ask", s.askHandler)
	api.HandleFunc("/api/status", s.statusHandler)
	api.HandleFunc("/api/activity", s.activityHandler)
	api.HandleFunc("/api/coverage", s.coverageHandler)
	api.HandleFunc("/api/overview", s.overviewHandler)
	api.HandleFunc("/api/events", s.eventsHandler)
	api.HandleFunc("/api/push", s.pushHandler)
	api.HandleFunc("/api/push/status", s.pushStatusHandler)
	api.HandleFunc("/api/push/remove", s.pushRemoveHandler)
	api.HandleFunc("/api/push/test", s.pushTestHandler)
	api.HandleFunc("/api/releases", releasesGone)
	api.HandleFunc("/api/releases/", releasesGone)
	api.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	})
	mux := http.NewServeMux()
	mux.Handle("/api/", s.auth.Middleware(s.recordScheme(api)))
	mux.Handle("/api/session", s.auth.requireHTTPS(
		s.auth.sessionCheck(s.recordScheme(
			http.HandlerFunc(sessionHandler)))))
	if s.opts.MCP {
		mux.Handle("/mcp", s.auth.Middleware(s.recordScheme(
			mcp.Handler(api, mcp.Info{Version: version.Short()}))))
	}
	if a := s.auth; a.sso != nil && a.sso.signin != nil {
		login, callback := a.sso.signin.paths()
		mux.Handle(login, a.requireHTTPS(
			http.HandlerFunc(a.signinStart)))
		mux.Handle(callback, a.requireHTTPS(
			http.HandlerFunc(a.signinCallback)))
	}
	mux.HandleFunc("/login", s.auth.loginHandler)
	mux.HandleFunc("/logout", s.auth.logoutHandler)
	mux.Handle("/", s.assets)
	return securityHeaders(accessLog(compress(mux)), s.sendHSTS)
}

// sendHSTS reports whether a response carries Strict-Transport-Security:
// in shared mode, over https.
func (s *Server) sendHSTS(r *http.Request) bool {
	return s.opts.shared() && s.auth.isHTTPS(r)
}
