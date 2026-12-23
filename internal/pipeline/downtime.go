package pipeline

import (
	"sort"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// snapshotTimeKey stores when the fingerprints were written. Changes found
// at startup happened after it, so they are dated there: that keeps them
// before the failures they may have caused.
const snapshotTimeKey = "~snapshot.time"

// kindTimePrefix keys the snapshot time of one kind's fingerprints, as
// in "~snapshot.time/Secret". Every snapshot writes it for each tracked
// kind, so a kind with the key was covered: an object of it without a
// saved fingerprint was created after the snapshot. A carried kind keeps
// the time its entries were taken at. The key has a single slash, so it
// never parses as an entity.
const kindTimePrefix = snapshotTimeKey + "/"

// DowntimeActor attributes changes that happened while kwatch was not
// running; the real actor is no longer knowable.
const DowntimeActor = "unknown (changed while kwatch was down)"

// fingerprintAttributes are, per kind, the attributes whose change is a
// meaningful change. They mirror what the schemas diff.
var fingerprintAttributes = map[inventory.Kind][]string{
	kube.KindDeployment:    {kube.AttrTemplateHash, kube.AttrReplicas},
	kube.KindStatefulSet:   {kube.AttrTemplateHash, kube.AttrReplicas},
	kube.KindDaemonSet:     {kube.AttrTemplateHash},
	kube.KindCronJob:       {kube.AttrTemplateHash},
	kube.KindSecret:        {kube.AttrDataDigest},
	kube.KindConfigMap:     {kube.AttrDataDigest},
	kube.KindService:       {kube.AttrSelector, kube.AttrPorts},
	kube.KindNetworkPolicy: {kube.AttrPolicyDigest},
	kube.KindNode:          {kube.AttrKubelet, kube.AttrTaints},
	// What admits, provisions and pulls for every pod of a namespace
	// or cluster: an edit made while kwatch was down can be why pods
	// fail after the restart.
	kube.KindValidatingHook: {kube.AttrFailurePolicy,
		kube.AttrWebhookNames},
	kube.KindMutatingWebhook: {kube.AttrFailurePolicy,
		kube.AttrWebhookNames},
	kube.KindAccount:      {kube.AttrAccountPullSecrets},
	kube.KindStorageClass: {kube.AttrProvisioner, kube.AttrBindingMode},
	kube.KindNamespace:    {kube.AttrPodSecurity},
	kube.KindLimitRange:   {kube.AttrLimitsDigest},
}

// dataDigestName is the name the values digest of a Secret or ConfigMap
// is saved under. Older versions saved it under the attribute's own
// name, where an object listed at start was digested twice and one seen
// later once, so those values cannot be compared: a fingerprint without
// this name says nothing about the values.
const dataDigestName = "data.sum"

// savedName is the name an attribute has in a fingerprint.
func savedName(attribute string) string {
	if attribute == kube.AttrDataDigest {
		return dataDigestName
	}
	return attribute
}

// downtimePaths name an attribute as the live diff of its kind does, so
// the change reads the same whether kwatch saw it or found it later.
var downtimePaths = map[string]string{
	kube.AttrTemplateHash:       "spec.template",
	kube.AttrPodSecurity:        "labels.pod-security",
	kube.AttrLimitsDigest:       "spec.limits",
	kube.AttrAccountPullSecrets: "imagePullSecrets",
	kube.AttrProvisioner:        "provisioner",
	kube.AttrBindingMode:        "volumeBindingMode",
}

// Fingerprints summarises the tracked objects of the model, keyed by
// entity, for the state file, with the snapshot time and a time key per
// tracked kind.
func Fingerprints(
	model inventory.Reader, now time.Time,
) map[string]any {
	at := now.UTC().Format(time.RFC3339)
	out := map[string]any{snapshotTimeKey: at}
	for kind, attrs := range fingerprintAttributes {
		out[kindTimePrefix+string(kind)] = at
		for _, id := range model.Entities(kind) {
			if !model.Exists(id) {
				continue
			}
			out[id.String()] = fingerprint(model, id, attrs)
		}
	}
	return out
}

// fingerprintEscaper protects the separator inside a value: ";" and the
// escape character itself get a backslash. A fingerprint saved before
// this has neither in a value that mattered, and reads the same way.
var fingerprintEscaper = strings.NewReplacer(`\`, `\\`, ";", `\;`)

// fingerprint reads the tracked attributes one by one: a snapshot of the
// whole entity would copy every attribute of every tracked object.
func fingerprint(
	model inventory.Reader, id inventory.EntityID, attrs []string,
) string {
	parts := make([]string, 0, len(attrs))
	for _, name := range attrs {
		value := ""
		if attribute, ok := model.Attribute(id, name); ok {
			value = attribute.Value.AsText()
		}
		parts = append(parts,
			savedName(name)+"="+fingerprintEscaper.Replace(value))
	}
	return strings.Join(parts, ";")
}

// DowntimeChanges compares saved fingerprints with the current model and
// returns a Changed observation for every tracked object that was
// edited, deleted or created while kwatch was down, in deterministic
// order. Only kinds synced reports as fully listed are compared; a nil
// synced treats every kind as synced. A creation is reported only for a
// kind the saved snapshot covered, so the first run reports none.
func DowntimeChanges(
	model inventory.Reader, saved map[string]string,
	synced func(inventory.Kind) bool, now time.Time,
) []inventory.Observation {
	current := Fingerprints(model, now)
	var observations []inventory.Observation
	for _, key := range fingerprintKeys(current, saved) {
		id, ok := inventory.ParseEntityID(key)
		if !ok || !kindSynced(synced, id.Kind) {
			continue
		}
		if _, tracked := fingerprintAttributes[id.Kind]; !tracked {
			continue
		}
		change, changed := downtimeChange(saved, current, key, id.Kind)
		if !changed {
			continue
		}
		change.At = changeTime(saved, id.Kind, now)
		change.Actor = DowntimeActor
		observations = append(observations, inventory.Observation{
			Kind: inventory.Changed, Source: kube.ObservationSource, At: now,
			Entity: id, Change: change,
		})
	}
	return observations
}

// downtimeChange classifies one tracked key: an edit when both
// fingerprints exist and differ, a deletion when only the saved one
// exists, and a creation when only the current one exists and the
// snapshot covered the kind. It reports false when nothing changed.
func downtimeChange(
	saved map[string]string, current map[string]any, key string,
	kind inventory.Kind,
) (inventory.Change, bool) {
	before, known := saved[key]
	after, present := current[key].(string)
	switch {
	case known && present && before != after:
		fields := fingerprintFields(before, after)
		if len(fields) == 0 {
			// Only the spelling differs (an older escape or digest
			// name): no edit.
			return inventory.Change{}, false
		}
		return inventory.Change{Fields: fields}, true
	case known && !present:
		return inventory.Change{Deleted: true}, true
	case !known && present && saved[kindTimePrefix+string(kind)] != "":
		return inventory.Change{Created: true}, true
	}
	return inventory.Change{}, false
}

// fingerprintKeys lists the keys of both fingerprint sets, sorted and
// each once.
func fingerprintKeys(
	current map[string]any, saved map[string]string,
) []string {
	keys := make([]string, 0, len(current)+len(saved))
	for key := range current {
		keys = append(keys, key)
	}
	for key := range saved {
		if _, ok := current[key]; !ok {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

// kindSynced reports whether synced treats kind as fully listed; a nil
// synced treats every kind so.
func kindSynced(synced func(inventory.Kind) bool, kind inventory.Kind) bool {
	return synced == nil || synced(kind)
}

// changeTime dates a downtime change of kind at the snapshot its saved
// fingerprint was taken at, or at now without one.
func changeTime(
	saved map[string]string, kind inventory.Kind, now time.Time,
) time.Time {
	at, err := time.Parse(time.RFC3339, snapshotOf(saved, kind))
	if err != nil {
		return now
	}
	return at
}

// fingerprintFields lists the attributes that differ between two
// fingerprints. A values digest the saved one does not hold is not one
// (see dataDigestName).
func fingerprintFields(before, after string) []inventory.FieldChange {
	old := parseFingerprint(before)
	var fields []inventory.FieldChange
	for _, part := range splitFingerprint(after) {
		name, value, _ := strings.Cut(part, "=")
		previous, saved := old[name]
		if name == dataDigestName && !saved {
			continue
		}
		if previous != value {
			fields = append(fields, fingerprintField(name, old[name], value))
		}
	}
	return fields
}

// fingerprintField is one attribute that changed. The digest of a
// Secret's or ConfigMap's values names no key and must not be shown:
// the change is told as "data" with the edit word a live diff writes.
func fingerprintField(name, before, after string) inventory.FieldChange {
	if name != dataDigestName {
		return inventory.FieldChange{
			Path: downtimePath(name), Before: before, After: after,
		}
	}
	edit := "changed"
	switch {
	case before == "":
		edit = "added"
	case after == "":
		edit = "removed"
	}
	return inventory.FieldChange{Path: "data", After: edit}
}

// downtimePath maps an attribute to the path the live diff would use;
// the template hash becomes the path rollout rules recognise.
func downtimePath(attribute string) string {
	if path, ok := downtimePaths[attribute]; ok {
		return path
	}
	return attribute
}

func parseFingerprint(value string) map[string]string {
	out := map[string]string{}
	for _, part := range splitFingerprint(value) {
		name, v, _ := strings.Cut(part, "=")
		out[name] = v
	}
	return out
}

// splitFingerprint cuts a fingerprint at its unescaped ";" and undoes
// the escapes of each part. A backslash before any other character is
// kept as it is, so older fingerprints read as they always did.
func splitFingerprint(value string) []string {
	var parts []string
	var cur strings.Builder
	for i := 0; i < len(value); i++ {
		switch c := value[i]; {
		case c == '\\' && i+1 < len(value) &&
			(value[i+1] == '\\' || value[i+1] == ';'):
			i++
			cur.WriteByte(value[i])
		case c == ';':
			parts = append(parts, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	return append(parts, cur.String())
}
