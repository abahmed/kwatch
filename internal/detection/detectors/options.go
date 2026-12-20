package detectors

import "time"

// Option changes a default of the production detector set.
type Option func(*settings)

type settings struct {
	certWindow time.Duration
}

// WithCertWindow sets how long before its end a TLS certificate that
// nothing renews is a finding. Zero or less turns the finding off.
func WithCertWindow(d time.Duration) Option {
	return func(s *settings) {
		if d <= 0 {
			d = -1
		}
		s.certWindow = d
	}
}
