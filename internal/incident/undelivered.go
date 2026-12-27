package incident

import "time"

// WithoutDelivery is a copy of p that reads as one no message reached,
// for counts that only include what a channel accepted. The decision to
// announce it is not a delivery.
func (p Incident) WithoutDelivery() Incident {
	p.Announced = time.Time{}
	p.sent.told = false
	p.Delivery = Delivery{}
	return p
}
