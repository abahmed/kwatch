package v1beta1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object

// KwatchConfig is the schema for the kwatch deployment configuration.
type KwatchConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec KwatchConfigSpec `json:"spec"`
}

// KwatchConfigSpec defines the desired kwatch configuration. It mirrors
// the configuration file; see the configuration reference for each field.
type KwatchConfigSpec struct {
	App              AppConfig              `json:"app,omitempty"`
	Telemetry        TelemetryConfig        `json:"telemetry,omitempty"`
	Upgrader         map[string]interface{} `json:"upgrader,omitempty"`
	HeartbeatMonitor HeartbeatMonitorConfig `json:"heartbeatMonitor,omitempty"`
	Maintenance      MaintenanceConfig      `json:"maintenance,omitempty"`
	// ClusterCheckins is deprecated and ignored: kwatch no longer sends
	// cluster check-ins. It stays so existing KwatchConfig objects load.
	ClusterCheckins *bool `json:"clusterCheckins,omitempty"`

	Namespaces        []string `json:"namespaces,omitempty"`
	Reasons           []string `json:"reasons,omitempty"`
	NamespaceSelector string   `json:"namespaceSelector,omitempty"`

	IgnoreContainerNames    []string `json:"ignoreContainerNames,omitempty"`
	IgnorePodNames          []string `json:"ignorePodNames,omitempty"`
	IgnoreContainerMessages []string `json:"ignoreContainerMessages,omitempty"`
	IgnoreNodeReasons       []string `json:"ignoreNodeReasons,omitempty"`
	IgnoreNodeMessages      []string `json:"ignoreNodeMessages,omitempty"`

	Silences            []SilenceRule     `json:"silences,omitempty"`
	ResyncSeconds       int               `json:"resyncSeconds,omitempty"`
	SeverityByOwnerKind map[string]string `json:"severityByOwnerKind,omitempty"`
	SeverityByReason    map[string]string `json:"severityByReason,omitempty"`

	ActiveProbeMonitor MonitorConfig     `json:"activeProbeMonitor,omitempty"`
	Crd                MonitorConfig     `json:"crd,omitempty"`
	Templates          map[string]string `json:"templates,omitempty"`
	Runbooks           map[string]string `json:"runbooks,omitempty"`
	AuditLog           AuditLogConfig    `json:"auditLog,omitempty"`
}

// MonitorConfig is intentionally open-ended because monitor options evolve
// independently from the CRD version. The CRD remains the source of truth for
// validation while typed clients can round-trip newly added options safely.
type MonitorConfig map[string]interface{}

// The Enabled switches below are pointers so an explicit false survives
// omitempty: a plain bool would drop `enabled: false` when encoded, and the
// object would read as "not set".
type MaintenanceConfig struct {
	Enabled         *bool  `json:"enabled,omitempty"`
	Annotation      string `json:"annotation,omitempty"`
	UntilAnnotation string `json:"untilAnnotation,omitempty"`
}

// TelemetryConfig is no longer used. It stays so existing KwatchConfig
// objects load.
type TelemetryConfig struct {
	Enabled *bool `json:"enabled,omitempty"`
}

// AuditLogConfig omits the output path: KwatchConfig cannot choose where
// kwatch writes files.
type AuditLogConfig struct {
	Enabled *bool `json:"enabled,omitempty"`
}

// HeartbeatMonitorConfig omits the URL: it can carry a token, so it is
// only accepted from the mounted configuration file.
type HeartbeatMonitorConfig struct {
	Enabled  *bool `json:"enabled,omitempty"`
	Interval int   `json:"interval,omitempty"`
}

// AppConfig omits the outbound proxy and TLS trust settings: they decide
// who can observe provider credentials, so only the mounted configuration
// sets them.
type AppConfig struct {
	ClusterName           string `json:"clusterName,omitempty"`
	DisableStartupMessage *bool  `json:"disableStartupMessage,omitempty"`
	LogFormatter          string `json:"logFormatter,omitempty"`
	Environment           string `json:"environment,omitempty"`
}

type SilenceRule struct {
	Namespaces        []string `json:"namespaces,omitempty"`
	Reasons           []string `json:"reasons,omitempty"`
	PodNamePatterns   []string `json:"podNamePatterns,omitempty"`
	ContainerNames    []string `json:"containerNames,omitempty"`
	ContainerMessages []string `json:"containerMessages,omitempty"`
	EventMessages     []string `json:"eventMessages,omitempty"`
	NodeReasons       []string `json:"nodeReasons,omitempty"`
	NodeMessages      []string `json:"nodeMessages,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object

// KwatchConfigList contains a list of KwatchConfig.
type KwatchConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []KwatchConfig `json:"items"`
}
