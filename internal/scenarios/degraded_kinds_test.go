package scenarios

import (
	"sort"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/replay"
)

// maxForbiddenKinds bounds the kinds one scenario loses, one at a time.
const maxForbiddenKinds = 4

// optionalKinds are the kinds kwatch can work without: access to them
// is the first thing a restricted installation lacks. The workload and
// node kinds are not here; without them there is nothing to explain.
// Kinds of any other API group are optional too.
var optionalKinds = map[inventory.Kind]bool{
	"endpointslice": true, "endpoints": true, "service": true,
	"secret": true, "configmap": true, "networkpolicy": true,
	"poddisruptionbudget": true, "resourcequota": true,
	"limitrange": true, "storageclass": true, "persistentvolume": true,
	"persistentvolumeclaim": true, "horizontalpodautoscaler": true,
	"ingress": true, "serviceaccount": true, "role": true,
	"rolebinding": true, "clusterrole": true, "clusterrolebinding": true,
	"validatingwebhookconfiguration": true,
	"mutatingwebhookconfiguration":   true,
	"certificatesigningrequest":      true, "volumesnapshot": true,
	"volumeattachment": true, "apiservice": true,
	"controllerrevision": true, "customresourcedefinition": true,
	"certificate": true, "clusterissuer": true, "helmrelease": true,
	"postgrescluster": true, "externalsecret": true, "gateway": true,
	"httproute": true, "gadget": true,
}

// forbiddenDegradations remove one optional kind at a time, as when the
// permission to list it is missing, and then every event. The kind is
// unsynced, so detectors skip it and a reference to it reads "can't
// see", never "does not exist". Events are absent, and their pseudo kind
// is unsynced, as when the permission to read them is missing.
func forbiddenDegradations(in degradeInput) []degradation {
	var out []degradation
	events := filterNotes(in.log.Entries,
		func(replay.Entry) bool { return true })
	for _, d := range in.variant("forbidden-events", "no events",
		events) {
		d.hidden = append(d.hidden, kube.KindEvent)
		out = append(out, d)
	}
	for _, kind := range forbiddenCandidates(in) {
		ed := dropKind(in.log.Entries, kind)
		for _, d := range in.variant("forbidden-"+string(kind),
			"cannot list "+string(kind), ed) {
			d.hidden = append(d.hidden, kind)
			out = append(out, d)
		}
	}
	return out
}

// forbiddenCandidates are the optional kinds the scenario shows and the
// label does not already hide, a seeded few of them.
func forbiddenCandidates(in degradeInput) []inventory.Kind {
	hidden := kindSet(in.e.hiddenKinds())
	seen := map[inventory.Kind]bool{}
	var kinds []inventory.Kind
	for _, en := range in.log.Entries {
		id := en.Observation.Entity
		if seen[id.Kind] || hidden[id.Kind] || isNote(en) ||
			!(optionalKinds[id.Kind] || id.Group != "") {
			continue
		}
		seen[id.Kind] = true
		kinds = append(kinds, id.Kind)
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i] < kinds[j] })
	in.rng.Shuffle(len(kinds), func(i, j int) {
		kinds[i], kinds[j] = kinds[j], kinds[i]
	})
	return kinds[:min(len(kinds), maxForbiddenKinds)]
}

// dropKind removes every observation of the kind's objects. Events
// about them stay: those are listed on their own.
func dropKind(entries []replay.Entry, kind inventory.Kind) edit {
	out := make([]replay.Entry, 0, len(entries))
	changed := 0
	for _, en := range entries {
		if en.Observation.Entity.Kind == kind && !isNote(en) {
			changed++
			continue
		}
		out = append(out, en)
	}
	return edit{entries: out, changed: changed}
}
