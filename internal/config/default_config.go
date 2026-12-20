package config

// DefaultConfig returns the configuration used before any overlay.
func DefaultConfig() *Config {
	return &Config{
		App: App{LogFormatter: "text"},
		// Official builds report a small anonymous adoption heartbeat once a
		// week. Development builds and CI remain suppressed.
		Telemetry: Telemetry{Enabled: true},
		RootCause: RootCause{LogLines: true},
		License:   License{Endpoint: DefaultLicenseEndpoint},
		// Informers are event-driven; a periodic resync is a cheap safety net
		// for a watch event lost during an API server disruption.
		ResyncSeconds: 300,
		// Old problems age out after 30 days (incident/old_problem.go).
		OldProblemDays: 30,
		CertExpiryDays: 14,
		Maintenance: MaintenanceConfig{
			Enabled:         true,
			Annotation:      "kwatch.dev/maintenance",
			UntilAnnotation: "kwatch.dev/maintenance-until",
		},
		ActiveProbeMonitor: ActiveProbeMonitor{
			IntervalSeconds: 30, TimeoutSeconds: 5,
			FailureThreshold: 3, DependencySlowMs: 1000,
		},
		Upgrader: Upgrader{DisableUpdateCheck: false},
		WeeklySummary: WeeklySummary{
			Day: DefaultWeeklySummaryDay, Hour: DefaultWeeklySummaryHour,
			Timezone: DefaultWeeklySummaryTimezone,
		},
		HealthCheck: HealthCheck{
			Enabled: true,
			Port:    8060,
		},
		Dashboard: Dashboard{
			Enabled: false,
			Port:    8061,
		},
		Alertmanager: Alertmanager{
			Port:      8062,
			RateLimit: AlertmanagerRateLimit{PerMinute: 60},
		},
		AuditLog: AuditLogConfig{Enabled: true, Output: "stdout"},
		Watch: WatchConfig{
			Secrets: true, ConfigMaps: true,
		},
		Redact: RedactConfig{Entropy: true},
		Investigation: InvestigationConfig{
			Logs: true, SampleLogs: true},
	}
}
