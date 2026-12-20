package status

import (
	"time"

	"github.com/abahmed/kwatch/internal/feature"
)

// Bounds keep /status small however big the cluster is.
const (
	MaxProblems = 20
	MaxZones    = 12
	MaxGaps     = 25
	maxLine     = 240
)

// AlertingNone is Report.Alerting when no alert destination is
// configured: kwatch watches but nothing can reach anyone.
const AlertingNone = "none_configured"

// AlertingNoneLabel is the text form of AlertingNone.
const AlertingNoneLabel = "Alerting: no destination"

// Report is everything /status shows.
type Report struct {
	At      time.Time `json:"at"`
	Cluster string    `json:"cluster,omitempty"`
	// Alerting is AlertingNone when no destination is configured;
	// empty otherwise.
	Alerting string `json:"alerting,omitempty"`
	// Problems are the open incidents.
	Problems Problems `json:"problems"`
	// ControlPlane is the state of the components kwatch probes.
	ControlPlane []Component `json:"controlPlane"`
	// Upgrade answers "is it safe to upgrade the cluster?".
	Upgrade Readiness `json:"upgradeReadiness"`
	// Zones is the state of each availability zone.
	Zones Zones `json:"zones"`
	// Gaps is what kwatch cannot see.
	Gaps []Gap `json:"coverageGaps"`
	// CauseChecks says, per propagation rule, how often recovery
	// followed a change to the named cause. It is display only.
	CauseChecks []CauseCheck `json:"causeChecks,omitempty"`
	// LikelyMisses are the incidents of the last seven days whose
	// recovery followed a change to something other than the cause they
	// named, newest first, at most 50. They are for review only.
	LikelyMisses []LikelyMiss `json:"likelyMisses,omitempty"`
	// Unexplained counts, over the last seven days, what kwatch saw but
	// could not explain. It is display only.
	Unexplained Unexplained `json:"unexplained"`
	// Edition names the product edition ("Community" or "Pro"); empty
	// for a report that does not say.
	Edition string `json:"edition,omitempty"`
	// ProInactive names the Pro features the configuration sets and the
	// edition does not run.
	ProInactive []string `json:"proFeaturesInactive,omitempty"`
	// ProDetectorsOff names the Pro detector families the edition does
	// not run.
	ProDetectorsOff []string `json:"proDetectorsNotRunning,omitempty"`
	// Observability words the metrics and log backends kwatch reads,
	// or says they are off and why; empty for a report that does not
	// say.
	Observability string `json:"observability,omitempty"`
	// CommunitySends names the provider a capped edition sends to and the
	// ones it leaves inactive, such as "slack (inactive: pagerduty)".
	CommunitySends string `json:"communitySends,omitempty"`
	// ProChecks counts the Pro findings a Community edition found over
	// the last seven days and does not show; nil for Pro or when Pro
	// hints are off. The installer's License / Pro screen reads its
	// line.
	ProChecks *feature.WithheldCounts `json:"-"`
	// License is the licensing state; nil for a report that does not say.
	License *License `json:"license,omitempty"`
	// Brief leaves the self-check and unexplained sections out of the
	// text. Community reports are brief.
	Brief bool `json:"-"`
}

// Unexplained is the unexplained counts of the last seven days.
type Unexplained struct {
	// Events counts Warning events whose reason kwatch has no entry
	// for; Incidents counts incidents whose cause stayed unclear.
	Events    int `json:"events"`
	Incidents int `json:"incidents"`
	// Top are the largest reasons, most first.
	Top []UnexplainedRow `json:"top,omitempty"`
}

// UnexplainedRow is one failure mode and quoted reason with its count.
type UnexplainedRow struct {
	// Kind is "event" or "incident".
	Kind   string `json:"kind"`
	Mode   string `json:"mode"`
	Reason string `json:"reason"`
	Count  int    `json:"count"`
	// Sample is the latest quoted evidence, already redacted.
	Sample string `json:"sample,omitempty"`
}

// CauseCheck is one rule's self-check over the last seven days.
type CauseCheck struct {
	Rule           string `json:"rule"`
	Confirmed      int    `json:"confirmed"`
	OtherChanged   int    `json:"otherChanged"`
	NothingChanged int    `json:"nothingChanged"`
	Total          int    `json:"total"`
	// Text is "cause confirmed by the fix in N of M resolved incidents
	// (last 7 days)".
	Text string `json:"text"`
}

// LikelyMiss is one incident whose recovery followed a change to
// something other than the cause it named: that cause was likely wrong.
// ExportSince and ExportUntil bound the window to export it with
// `kwatch replay-export` (the recording holds 48 hours).
type LikelyMiss struct {
	ID          string    `json:"id"`
	Rule        string    `json:"rule"`
	Root        string    `json:"root"`
	Other       string    `json:"other,omitempty"`
	Change      string    `json:"change,omitempty"`
	Opened      time.Time `json:"opened"`
	Resolved    time.Time `json:"resolved"`
	ExportSince time.Time `json:"exportSince"`
	ExportUntil time.Time `json:"exportUntil"`
}

// Problems are the open incidents, the worst first.
type Problems struct {
	Open  int       `json:"open"`
	Items []Problem `json:"items"`
	// More counts the open incidents the list leaves out.
	More int `json:"more,omitempty"`
}

// Problem is one open incident.
type Problem struct {
	ID    string `json:"id"`
	Tier  string `json:"tier"`
	State string `json:"state"`
	// Root is the entity blamed, as "kind namespace/name".
	Root       string    `json:"root"`
	OpenedAt   time.Time `json:"openedAt"`
	AgeSeconds int64     `json:"ageSeconds"`
	// Cause is the one-line statement a message would lead with.
	Cause string `json:"cause"`
}

// Component is one control plane component.
type Component struct {
	Name string `json:"name"`
	// State is "ok", "problem" or "unknown" (not probed).
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
}

// Zones is the zone health, assessed only with two or more zones.
type Zones struct {
	Assessed bool   `json:"assessed"`
	Items    []Zone `json:"items,omitempty"`
}

// Zone is the state of one availability zone.
type Zone struct {
	Name        string `json:"name"`
	Nodes       int    `json:"nodes"`
	NotReady    int    `json:"nodesNotReady"`
	FailingPods int    `json:"failingPods"`
	// Concentrated is set when every failure of the cluster is in this
	// zone and the other zones are healthy.
	Concentrated bool `json:"concentrated,omitempty"`
}

// Gap is something kwatch cannot see, and why.
type Gap struct {
	What   string `json:"what"`
	Reason string `json:"reason"`
}

// ConflictHint tells an operator whose license is bound to another cluster
// where to move it.
const ConflictHint = "license is bound to another cluster — move it " +
	"from the installer's License / Pro menu or transfer it at " +
	"https://kwatch.dev/account"

// License is the licensing section of /status. It never carries the key,
// only the masked license ID.
type License struct {
	Edition string `json:"edition"`
	State   string `json:"state"`
	Plan    string `json:"plan,omitempty"`
	// LID is the masked license ID.
	LID string `json:"lid,omitempty"`
	// DaysLeft counts whole days to the license expiry, never negative.
	DaysLeft    *int       `json:"daysLeft,omitempty"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	GraceUntil  *time.Time `json:"graceUntil,omitempty"`
	LastRenew   *time.Time `json:"lastRenew,omitempty"`
	NextAttempt *time.Time `json:"nextAttempt,omitempty"`
	Reason      string     `json:"reason,omitempty"`
	Hint        string     `json:"hint,omitempty"`
}
