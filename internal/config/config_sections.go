package config

// InvestigationConfig tunes the evidence kwatch gathers for an incident.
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
