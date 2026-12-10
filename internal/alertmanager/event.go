package alertmanager

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Results of one alert, as the audit log and the pipeline name them.
const (
	ResultAttached     = "attached"
	ResultInvestigated = "investigated"
	ResultOpened       = "opened"
	ResultNoWorkload   = "no_workload"
	ResultNotFound     = "not_found"
	ResultSkipped      = "skipped"
)

// Event is one alert that resolved to an object, ready for the pipeline.
// Text fields are redacted and bounded.
type Event struct {
	// Key is the dedup identity; Batch.Release takes the event back by it.
	Key           string
	Fingerprint   string
	GroupKey      string
	Alertname     string
	Severity      string
	Status        string
	Summary       string
	StartsAt      time.Time
	EndsAt        time.Time
	GeneratorHost string
	// Object is what the labels named; Chain is Object then its owners.
	Object inventory.EntityID
	Chain  []inventory.EntityID
}

// Batch is one webhook request: one Alertmanager group.
type Batch struct {
	// Release forgets an event's alert, so its next resend is delivered
	// again. The consumer calls it for an event it could not take.
	Release         func(Event)
	At              time.Time
	Events          []Event
	TruncatedAlerts int
}

// Sink takes a batch for the decision loop. It never blocks and returns
// how many events it accepted; the rest are counted skipped.
type Sink interface {
	Submit(Batch) int
}
