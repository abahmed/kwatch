package config

import (
	"strings"

	"github.com/abahmed/kwatch/internal/redact"
)

// Config is the YAML-facing kwatch configuration.
type Config struct {
	// App general configuration
	App App `yaml:"app"`

	// Telemetry configures the minimal adoption heartbeat.
	Telemetry Telemetry `yaml:"telemetry"`

	// License holds the kwatch Pro license key.
	License License `yaml:"license"`

	// ClusterCheckins is deprecated and ignored: kwatch no longer sends
	// cluster check-ins. It is still accepted so an older config loads,
	// and Warnings asks for its removal.
	ClusterCheckins *bool `yaml:"clusterCheckins,omitempty"`

	// Upgrader configuration
	Upgrader Upgrader `yaml:"upgrader"`

	// HeartbeatMonitor pings an external dead man's switch.
	HeartbeatMonitor HeartbeatMonitor `yaml:"heartbeatMonitor"`

	// HealthCheck configuration
	HealthCheck HealthCheck `yaml:"healthCheck"`

	// State tunes retention and the size cap of the state file.
	State StateConfig `yaml:"state"`

	// Dashboard configures the read-only incident dashboard API. Pro only,
	// off by default.
	Dashboard Dashboard `yaml:"dashboard"`

	// Maintenance names the annotations that mark deliberate maintenance.
	// Incidents whose objects are under maintenance are not delivered.
	Maintenance MaintenanceConfig `yaml:"maintenance"`

	// Namespaces is an optional list of namespaces that you want to watch or
	// forbid, if it's not provided it will watch all namespaces.
	// If you want to forbid a namespace, configure it with !<namespace name>
	// You can either set forbidden namespaces or allowed, not both
	Namespaces []string `yaml:"namespaces"`

	// Reasons is an  optional list of reasons that you want to watch or forbid,
	// if it's not provided it will watch all reasons.
	// If you want to forbid a reason, configure it with !<reason>
	// You can either set forbidden reasons or allowed, not both
	Reasons []string `yaml:"reasons"`

	// NamespaceSelector is a Kubernetes label selector for namespaces in
	// scope. Mutually exclusive with Namespaces.
	NamespaceSelector string `yaml:"namespaceSelector"`

	// IgnoreContainerNames optional list of container names to ignore
	IgnoreContainerNames []string `yaml:"ignoreContainerNames"`

	// IgnorePodNames optional list of pod name regexp patterns to ignore
	IgnorePodNames []string `yaml:"ignorePodNames"`

	// IgnoreContainerMessages optional list of substrings; a container
	// finding whose message contains any entry is silenced.
	IgnoreContainerMessages []string `yaml:"ignoreContainerMessages"`

	// IgnoreNodeReasons is an optional list of node reasons to silence.
	IgnoreNodeReasons []string `yaml:"ignoreNodeReasons"`
	// IgnoreNodeMessages is an optional list of node messages to silence.
	IgnoreNodeMessages []string `yaml:"ignoreNodeMessages"`

	// Silences is an optional list of silence rules.
	Silences []SilenceRule `yaml:"silences"`

	// Alert is a map contains a map of each provider configuration
	// e.g. {"slack": {"webhook": "URL"}}
	Alert map[string]map[string]interface{} `yaml:"alert"`

	// AllowedNamespaces, ForbiddenNamespaces are calculated internally
	// after populating Namespaces configuration
	AllowedNamespaces   []string
	ForbiddenNamespaces []string

	// AllowedReasons, ForbiddenReasons are calculated internally after
	// populating Reasons configuration
	AllowedReasons   []string
	ForbiddenReasons []string

	// ResyncSeconds is the interval (in seconds) for periodic informer
	// resyncs, a safety net for missed watch events. Zero disables it.
	ResyncSeconds int `yaml:"resyncSeconds"`

	// OldProblemDays is the age, in days, past which a problem that was
	// already there when kwatch first saw it is old: a low one opens no
	// incident and is only counted, and one that needs attention is
	// lowered to Low. Zero turns it off.
	OldProblemDays int `yaml:"oldProblemDays"`

	// SeverityByOwnerKind raises or lowers incidents by the kind of the
	// affected workload, e.g. {"StatefulSet": "critical"}.
	SeverityByOwnerKind map[string]string `yaml:"severityByOwnerKind"`

	// SeverityByReason overrides severity by reason and is checked before
	// the owner kind, e.g. {"OOMKilled": "critical"}.
	SeverityByReason map[string]string `yaml:"severityByReason"`

	// ActiveProbeMonitor performs explicitly configured HTTP, TCP, and DNS
	// checks. It is opt-in because Kubernetes cannot infer safe probe targets.
	ActiveProbeMonitor ActiveProbeMonitor `yaml:"activeProbeMonitor"`

	// CrdConfig configures the KwatchConfig CRD watcher.
	CrdConfig CrdConfig `yaml:"crd"`

	// Templates maps a reason (lowercased) to a Go text/template for plain
	// text providers. The template receives .Message and .Text.
	Templates map[string]string `yaml:"templates"`

	// Runbooks maps reasons to documentation URLs added to the steps of a
	// incident with that reason.
	Runbooks map[string]string `yaml:"runbooks"`

	// AuditLog configures the JSON decision log.
	AuditLog AuditLogConfig `yaml:"auditLog"`

	// Kubelet configures the direct connection to each node's kubelet.
	Kubelet KubeletConfig `yaml:"kubelet"`

	// Watch turns optional watched resources on or off.
	Watch WatchConfig `yaml:"watch"`
	// Redact tunes secret redaction; it is on in every edition.
	Redact RedactConfig `yaml:"redact"`
	// Investigation tunes what Pro reads to gather evidence.
	Investigation InvestigationConfig `yaml:"investigation"`

	// Runtime is the defensive snapshot of derived configuration used by
	// composition and runtime components. It is never decoded from YAML.
	Runtime RuntimeConfig `yaml:"-"`
	// syntheticSilences counts trailing rules generated from legacy ignore*
	// fields. It is derived state and is never serialized.
	syntheticSilences int
	// unknownKeys are config keys the file sets that no field reads, such
	// as removed options or typos. They are logged, never fatal.
	unknownKeys []string
	// envWarnings are the deployment environment values that were ignored
	// (an unparsable boolean). Derived state, never serialized.
	envWarnings []string
	// fileWarnings are findings about how the file was written, such as a
	// literal license key. They are known only before expansion.
	fileWarnings []string
}

// Telemetry configures the minimal adoption heartbeat. It is enabled
// for official builds by default and can be disabled by the operator.
// Telemetry is the weekly adoption heartbeat: a per-cluster UUID and the
// kwatch version, nothing else. On by default, and announced at startup with
// the endpoint and effective setting without exposing the payload.
type Telemetry struct {
	Enabled bool `yaml:"enabled"`
}

// License configures the kwatch Pro license. The key is a credential:
// reference it with ${ENV} or ${file:/path}, or set KWATCH_LICENSE_KEY,
// which wins over this file. It is never logged.
type License struct {
	// Key is the license key. Empty runs the Community edition.
	Key string `yaml:"key"`
	// Endpoint is the license server. It exists for testing only.
	Endpoint string `yaml:"endpoint"`
}

// DefaultLicenseEndpoint is the license server. It matches
// license.DefaultEndpoint (a test in internal/app keeps them equal).
const DefaultLicenseEndpoint = "https://api.kwatch.dev"

// App confing struct
type App struct {
	// ProxyURL to be used in outgoing http(s) requests except Kubernetes
	// requests to cluster
	ProxyURL string `yaml:"proxyURL"`

	// ClusterName to used in notifications to indicate which cluster has
	// issue
	ClusterName string `yaml:"clusterName"`

	// DisableUpdateCheck if set to true, welcome message will not be
	// sent to configured notification channels
	DisableStartupMessage bool `yaml:"disableStartupMessage"`

	// LogFormatter used for setting custom formatter when app prints logs
	LogFormatter string `yaml:"logFormatter"`

	// InsecureSkipTLSVerify if true, skips TLS certificate verification
	// on outbound HTTP calls (providers). Default false.
	InsecureSkipTLSVerify bool `yaml:"insecureSkipTLSVerify"`

	// CABundlePath is an optional path to a PEM file for custom CA
	// certificates used in outbound HTTP calls.
	CABundlePath string `yaml:"caBundlePath"`

	// HideProHints removes the one-line Pro note or teaser from
	// Community messages and the startup count of Pro findings. /status
	// still counts them. Default false.
	HideProHints bool `yaml:"hideProHints"`

	// DisableSelfAlerts stops the messages kwatch sends about itself
	// when one of its own parts stays degraded (kubelet reads, pod
	// logs, alert delivery, ...). Default false: they are sent.
	DisableSelfAlerts bool `yaml:"disableSelfAlerts"`

	// CommunityProvider names the alert provider the Community edition
	// keeps when more than one is configured (it runs one). Empty keeps
	// the first by name; a name that is not configured is warned about
	// and falls back the same way. Pro runs every provider.
	CommunityProvider string `yaml:"communityProvider"`

	// Environment says what the cluster is for: "production" (the
	// default, also when empty) or "non-production", which caps every
	// incident at Needs attention: nothing in the cluster pages.
	Environment string `yaml:"environment"`

	// GitOpsLinks maps a GitOps tool ("argocd", "flux", "helm") to the
	// address of its web page for one application, with {app} where
	// the application's name goes. Messages and the dashboard then link
	// a change to the application that deployed it. Empty: the
	// application is named without a link.
	GitOpsLinks map[string]string `yaml:"gitOpsLinks"`
}

// EnvironmentNonProduction is the app.environment value of a cluster
// that is not production.
const EnvironmentNonProduction = "non-production"

// NonProduction reports whether app.environment marks the cluster as
// not production.
func (a App) NonProduction() bool {
	return strings.EqualFold(strings.TrimSpace(a.Environment),
		EnvironmentNonProduction)
}

// Upgrader confing struct
type Upgrader struct {
	// DisableUpdateCheck if set to true, does not check for and
	// notify about kwatch updates
	DisableUpdateCheck bool `yaml:"disableUpdateCheck"`
	// NotifyProviders names the configured alert providers that receive
	// the update notice. Empty sends it to every provider.
	NotifyProviders []string `yaml:"notifyProviders"`
}

// CrdConfig configures the KwatchConfig CRD watcher.
type CrdConfig struct {
	// Enabled if set to true, watches KwatchConfig CRs for live config changes.
	Enabled bool `yaml:"enabled"`
}

// HealthCheck config struct
type HealthCheck struct {
	// Enabled if set to true, it will enable health check endpoint
	// By default, this value is true.
	Enabled bool `yaml:"enabled"`

	// Port is the port to listen on for health check requests
	// By default, this value is 8060
	Port int `yaml:"port"`

	// StatusEndpoint if set to true, serves the read-only /status
	// diagnostics view (open incidents with object names) on the health
	// port, without authentication. By default, this value is false.
	StatusEndpoint bool `yaml:"statusEndpoint"`

	// MetricsToken, when set, makes /metrics require the header
	// "Authorization: Bearer <token>". /healthz, /readyz and
	// /availabilityz stay open for probes. Use ${file:/path} to read it
	// from a mounted Secret; KWATCH_METRICS_TOKEN overrides it. By
	// default it is empty and /metrics is open.
	MetricsToken string `yaml:"metricsToken"`
}

// Dashboard configures the read-only incident dashboard API. It is Pro
// only and off by default. The dashboard runs on its own listener, never
// on the health port.
type Dashboard struct {
	// Enabled serves the read-only dashboard API on a separate listener.
	// By default, this value is false.
	Enabled bool `yaml:"enabled"`

	// Port is the port to listen on for dashboard requests.
	// By default, this value is 8061.
	Port int `yaml:"port"`

	// TrustedProxies lists the proxies (CIDRs or single addresses) that
	// terminate TLS in front of kwatch: an Ingress controller, Gateway,
	// Route or load balancer. X-Forwarded-For and X-Forwarded-Proto are
	// honoured only from these peers; the client is the first hop from
	// the right that is not itself trusted. With any entry, or with
	// kwatch's own TLS, the dashboard is shared: https only and a
	// Secure cookie. By default, the list is empty.
	TrustedProxies []string `yaml:"trustedProxies"`

	// TLSCertFile and TLSKeyFile make kwatch serve TLS on the dashboard
	// port itself, for a load balancer or node port that passes TCP
	// through. Both or neither.
	TLSCertFile string `yaml:"tlsCertFile"`
	TLSKeyFile  string `yaml:"tlsKeyFile"`

	// SessionLifetime is how long a dashboard sign-in lasts, as a Go
	// duration ("12h", "168h"), between 15m and 168h (7 days). Empty
	// keeps the default, 12h.
	SessionLifetime string `yaml:"sessionLifetime"`

	// SignInHelp is plain text the sign-in page shows above the link
	// "How to get the password": where people of this cluster find the
	// password. It is shown as text, never as HTML. At most 500
	// characters.
	SignInHelp string `yaml:"signInHelp"`
}

// AlertRoute defines routing filters for a provider. An incident matching at
// least one route is delivered; without routes everything is delivered.
type AlertRoute struct {
	// Namespaces is an optional list of allowed namespaces.
	Namespaces []string `yaml:"namespaces"`
	// Severities is an optional list of allowed severity levels.
	Severities []string `yaml:"severities"`
	// Reasons is an optional list of allowed reasons.
	Reasons []string `yaml:"reasons"`
	// Owners is an optional list of allowed owners: the kwatch.dev/owner
	// label or annotation of the failing workload, else of its
	// namespace. An incident with no owner matches no route that sets
	// Owners.
	Owners []string `yaml:"owners"`
}

// AuditLogConfig configures the JSON decision log.
type AuditLogConfig struct {
	// Enabled toggles audit logging. Default true; entries go to stdout unless
	// an output file is configured.
	Enabled bool `yaml:"enabled"`
	// Output is the destination for audit log entries: "stdout" (default) or a
	// file path.
	Output string `yaml:"output"`
}

// KubeletConfig configures how kwatch reads node stats and metrics
// directly from each kubelet on port 10250.
type KubeletConfig struct {
	// InsecureSkipVerify skips verification of the kubelet serving
	// certificate. Leave it false when kubelet serving certificates are
	// signed by the cluster CA; set it only for clusters whose kubelets
	// use self-signed certificates. Default false.
	InsecureSkipVerify bool `yaml:"insecureSkipVerify"`
}

// InvestigationConfig tunes the evidence Pro gathers for an incident.
type InvestigationConfig struct {
	// Logs reads container logs for evidence (redacted, bounded). When
	// false no log is read at all and the dashboard shows the log
	// section as turned off. Default true.
	Logs bool `yaml:"logs"`
	// SampleLogs samples a bounded slice of the log of Running and Ready
	// pods to find a burst of errors Kubernetes cannot see. It reads
	// nothing while Logs is false. Default true.
	SampleLogs bool `yaml:"sampleLogs"`
}

// WatchConfig turns optional watched resources on or off.
type WatchConfig struct {
	// Secrets watches Secrets (values are hashed, never stored). When
	// false kwatch needs no Secret RBAC and checks that need Secrets
	// report that they cannot verify. Default true.
	Secrets bool `yaml:"secrets"`
	// ConfigMaps watches ConfigMaps (values are hashed; host and endpoint
	// values are kept for dependency checks). When false kwatch needs no
	// ConfigMap RBAC and checks that need ConfigMaps report that they
	// cannot verify. Default true.
	ConfigMaps bool `yaml:"configmaps"`
}

// RedactConfig tunes redaction. The defaults suit nearly everyone.
type RedactConfig struct {
	// Entropy redacts tokens that look random, such as keys in formats no
	// pattern knows. Default true; KWATCH_REDACT_ENTROPY overrides it.
	Entropy bool `yaml:"entropy"`
	// Allow lists patterns (matched against a whole token) whose tokens
	// the entropy rule keeps. Patterns never override a key or format
	// rule.
	Allow []string `yaml:"allow"`
	// ExtraPatterns are your own patterns: every match is redacted. The
	// first group, when present, stays visible. At most 20.
	ExtraPatterns []RedactPattern `yaml:"extraPatterns"`
}

// RedactPattern is one extra redaction pattern.
type RedactPattern struct {
	Name    string `yaml:"name"`
	Pattern string `yaml:"pattern"`
}

// RedactOptions is the redaction setting as the redact package reads it.
func (c *Config) RedactOptions() redact.Options {
	o := redact.Options{Entropy: c.Redact.Entropy, Allow: c.Redact.Allow}
	for _, p := range c.Redact.ExtraPatterns {
		o.ExtraPatterns = append(o.ExtraPatterns,
			redact.ExtraPattern{Name: p.Name, Pattern: p.Pattern})
	}
	return o
}
