package scenarios

import "time"

// certificateExpiringUnrenewed: the certificate the service-b pods mount
// ends in twelve days, and nothing renews it (no cert-manager
// Certificate writes the Secret). Everything runs now, so it is a line
// in the digest that states the date, not an interruption.
func certificateExpiringUnrenewed() scenario {
	return scenario{
		expect: expectation{
			Name: "certificate-expiring-unrenewed",
			Description: "A mounted TLS certificate ends in twelve days " +
				"and nothing renews it: a digest line with the date.",
			Root: "secret/shop/bank-client-tls", Tier: "digest",
			MaxMessages: 2, Tail: duration(45 * time.Minute),
		},
		build: func(c *cluster) {
			certificatePool(c, c.start.Add(12*24*time.Hour))
			c.after(time.Minute)
		},
	}
}
