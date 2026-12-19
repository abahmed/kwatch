package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
)

func validPort(port int) bool {
	return port >= 1 && port <= 65535
}

// httpURLProblem describes a URL that is not absolute http or https, or
// returns "" when it is usable.
func httpURLProblem(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" {
		return "is not a valid URL with a host"
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Sprintf("has unsupported scheme %q", parsed.Scheme)
	}
	return ""
}

// tcpAddressProblem describes an address that is not host:port with a
// valid port, or returns "" when it is usable.
func tcpAddressProblem(address string) string {
	host, portText, err := net.SplitHostPort(address)
	if err != nil || host == "" {
		return "must be host:port"
	}
	port, err := strconv.Atoi(portText)
	if err != nil || !validPort(port) {
		return "has an invalid port"
	}
	return ""
}

// MinHeartbeatInterval is the shortest accepted heartbeat interval in
// seconds; faster pings only load the monitoring endpoint.
const MinHeartbeatInterval = 30

// validateHeartbeatMonitor rejects a negative or too short ping interval.
func validateHeartbeatMonitor(cfg *Config) []error {
	var errs []error
	if cfg.HeartbeatMonitor.Enabled && cfg.HeartbeatMonitor.Interval < 0 {
		errs = append(
			errs,
			errors.New(
				"heartbeatMonitor.interval must be >= 0 when "+
					"heartbeatMonitor.enabled is true",
			),
		)
	}
	if cfg.HeartbeatMonitor.Enabled &&
		cfg.HeartbeatMonitor.Interval > 0 &&
		cfg.HeartbeatMonitor.Interval < MinHeartbeatInterval {
		errs = append(errs, fmt.Errorf(
			"heartbeatMonitor.interval must be 0 (the default) or at "+
				"least %d seconds", MinHeartbeatInterval))
	}
	if cfg.HeartbeatMonitor.Enabled && cfg.HeartbeatMonitor.URL == "" {
		errs = append(
			errs,
			errors.New(
				"heartbeatMonitor.url must not be empty when "+
					"heartbeatMonitor.enabled is true",
			),
		)
	}
	if cfg.HeartbeatMonitor.Enabled && cfg.HeartbeatMonitor.URL != "" {
		if problem := httpURLProblem(cfg.HeartbeatMonitor.URL); problem != "" {
			errs = append(errs, fmt.Errorf(
				"heartbeatMonitor.url %s", problem))
		}
	}
	return errs
}

func validateActiveProbeMonitor(cfg *Config) []error {
	if !cfg.ActiveProbeMonitor.Enabled {
		return nil
	}
	m := cfg.ActiveProbeMonitor
	var errs []error
	if m.IntervalSeconds <= 0 {
		errs = append(errs, errors.New(
			"activeProbeMonitor.intervalSeconds must be > 0"))
	}
	if m.TimeoutSeconds <= 0 {
		errs = append(errs, errors.New(
			"activeProbeMonitor.timeoutSeconds must be > 0"))
	}
	if m.FailureThreshold <= 0 {
		errs = append(errs, errors.New(
			"activeProbeMonitor.failureThreshold must be > 0"))
	}
	errs = append(errs, validateDependencySlow(m)...)
	for _, target := range m.HTTP {
		errs = append(errs, validateHTTPProbeTarget(target)...)
	}
	for _, target := range m.TCP {
		if target.Name == "" || target.Address == "" {
			errs = append(errs, errors.New(
				"activeProbeMonitor.tcp targets require name and address"))
		} else if problem := tcpAddressProblem(target.Address); problem != "" {
			errs = append(errs, fmt.Errorf(
				"activeProbeMonitor.tcp %q address %s", target.Name, problem))
		}
	}
	for _, target := range m.DNS {
		if target.Name == "" || target.Host == "" {
			errs = append(errs, errors.New(
				"activeProbeMonitor.dns targets require name and host"))
		}
	}
	return errs
}

func validateHTTPProbeTarget(target HTTPProbeTarget) []error {
	var errs []error
	if target.Name == "" || target.URL == "" {
		errs = append(errs, errors.New(
			"activeProbeMonitor.http targets require name and url"))
	} else if problem := httpURLProblem(target.URL); problem != "" {
		errs = append(errs, fmt.Errorf(
			"activeProbeMonitor.http %q url %s", target.Name, problem))
	}
	if target.ExpectedStatus > 0 &&
		(target.ExpectedStatus < 100 || target.ExpectedStatus > 599) {
		errs = append(errs, errors.New(
			"activeProbeMonitor.http expectedStatus must be "+
				"between 100 and 599"))
	}
	if target.LatencyWarningMs > 0 && target.LatencyCriticalMs > 0 &&
		target.LatencyCriticalMs < target.LatencyWarningMs {
		errs = append(errs, errors.New(
			"activeProbeMonitor.http latencyCriticalMs must be "+
				">= latencyWarningMs"))
	}
	return errs
}

func validateProbes(cfg *Config) []error {
	return append(validateHeartbeatMonitor(cfg),
		validateActiveProbeMonitor(cfg)...)
}

// validateDependencySlow checks the slow-connect limit: zero is off, and
// a limit the probe timeout cuts short could never be reached.
func validateDependencySlow(m ActiveProbeMonitor) []error {
	switch {
	case m.DependencySlowMs < 0:
		return []error{errors.New(
			"activeProbeMonitor.dependencySlowMs must be >= 0")}
	case m.TimeoutSeconds > 0 &&
		m.DependencySlowMs >= m.TimeoutSeconds*1000:
		return []error{errors.New("activeProbeMonitor.dependencySlowMs " +
			"must be below activeProbeMonitor.timeoutSeconds")}
	}
	return nil
}
