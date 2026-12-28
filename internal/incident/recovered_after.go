package incident

import (
	"strings"
	"time"
	"unicode"

	"github.com/abahmed/kwatch/internal/format"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// RecoveryLead is how long before an incident recovered a change may
// fall and still be named as what the recovery followed.
const RecoveryLead = 10 * time.Minute

// maxAfterWhat bounds the words of RecoveredAfter.
const maxAfterWhat = 120

// RecoveredAfter is the change that came just before an incident
// recovered, in words. It fills what the existing fix record
// (fixedWhat, the Occurrence's FixWhat and the "Last recovered after" line)
// lacks: a GitOps deploy with its commit, and a change to an object the
// failure depends on rather than the root itself.
type RecoveredAfter struct {
	What string
	At   time.Time
	// On is what was changed and Actor who changed it. Older records
	// have neither, and then name nobody.
	On    inventory.EntityID `json:",omitzero"`
	Actor string             `json:",omitempty"`
}

// is reports that a words the change c.
func (a RecoveredAfter) is(c inventory.Change) bool {
	return a.On == c.Entity && a.At.Equal(c.At)
}

// wordedAfter is the change p's last fix is worded by when that is not
// the fix record: a deploy, or a change to what the failing object
// depends on, is told in its own words; the generic "change" and the
// silence of a root that did not change are not. Nil when the fix record
// words it.
func (p *Incident) wordedAfter() *RecoveredAfter {
	if p.FixedBy == nil || p.Fix == FixChange || p.Fix == FixNone {
		return p.Recovery.After
	}
	return nil
}

// recoveredAfter finds the change made in the RecoveryLead before
// recovered, after the failures began, that a person or a tool made to
// the root or to what its failures depend on: the fixing change, the
// change the cause blames, or one the journal linked. It is the latest
// such change, with the commit its GitOps tool deployed when the object
// records none. Nil when there is none.
func recoveredAfter(
	model inventory.Reader, p *Incident, recovered time.Time,
) *RecoveredAfter {
	latest := changeBefore(p, recovered, nil)
	if latest == nil {
		return nil
	}
	if model != nil {
		explain.WithDeploySource(model, latest)
	}
	what := changeWords(*latest)
	if what == "" {
		return nil
	}
	return &RecoveredAfter{What: clip(what, maxAfterWhat), At: latest.At,
		On: latest.Entity, Actor: latest.Actor}
}

// changeBefore is the latest change in the RecoveryLead before recovered
// that can be a fix and that only, when set, accepts.
func changeBefore(
	p *Incident, recovered time.Time, only func(inventory.Change) bool,
) *inventory.Change {
	from := recovered.Add(-RecoveryLead)
	if onset := p.Onset(); onset.After(from) {
		from = onset
	}
	var latest *inventory.Change
	for _, c := range afterCandidates(p) {
		if c.At.Before(from) || c.At.After(recovered) || notAFix(c) ||
			only != nil && !only(c) {
			continue
		}
		if latest == nil || c.At.After(latest.At) {
			found := c
			latest = &found
		}
	}
	return latest
}

// afterCandidates are the changes recoveredAfter chooses from.
func afterCandidates(p *Incident) []inventory.Change {
	out := append([]inventory.Change(nil), p.Journal.Changes...)
	if p.FixedBy != nil {
		out = append(out, *p.FixedBy)
	}
	if p.Cause != nil && p.Cause.Change != nil {
		out = append(out, *p.Cause.Change)
	}
	return out
}

// changeWords says what a change was, to read after "fixed by" or
// "recovered after", or "" for a plain edit: "deploy of commit 952c55b
// to api", "creation of Secret db-creds".
func changeWords(c inventory.Change) string {
	name := c.Entity.Name
	switch {
	case c.Commit != "" && format.ValidRevision(c.Commit):
		return "deploy of " + format.RevisionLabel(c.Commit) + " to " + name
	case c.Created:
		return "creation of " + upperKind(c.Entity) + " " + name
	case c.Deleted:
		return "deletion of " + upperKind(c.Entity) + " " + name
	}
	// A plain edit is worded by the existing fix record (FixChange,
	// FixConfig), not here.
	return ""
}

// joinedKinds are the kinds Kubernetes writes as joined words.
var joinedKinds = map[inventory.Kind]string{
	kube.KindConfigMap:     "ConfigMap",
	kube.KindReplicaSet:    "ReplicaSet",
	kube.KindStatefulSet:   "StatefulSet",
	kube.KindDaemonSet:     "DaemonSet",
	kube.KindCronJob:       "CronJob",
	kube.KindHPA:           "HorizontalPodAutoscaler",
	kube.KindEndpointSlice: "EndpointSlice",
	kube.KindAccount:       "ServiceAccount",
	kube.KindPVC:           "PersistentVolumeClaim",
	kube.KindPV:            "PersistentVolume",
	kube.KindStorageClass:  "StorageClass",
	kube.KindPriorityClass: "PriorityClass",
	kube.KindRuntimeClass:  "RuntimeClass",
}

// upperKind is the entity's kind as Kubernetes writes it: "Secret",
// "ConfigMap".
func upperKind(id inventory.EntityID) string {
	if name, ok := joinedKinds[id.Kind]; ok {
		return name
	}
	kind := strings.TrimSpace(string(id.Kind))
	if kind == "" {
		return "Object"
	}
	runes := []rune(kind)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}
