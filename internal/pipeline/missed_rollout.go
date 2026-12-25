package pipeline

import (
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// releaseSlack is how long before its record appears a template
// edit may be recorded: the controller makes the record right after it.
const releaseSlack = 5 * time.Second

// rolledOut reads a workload's last release from the records its
// controller keeps, a ReplicaSet or ControllerRevision per template: the
// newest was made when the template changed, and the one before is what
// it replaced. A rollback reuses an old record, whose creation does not
// date it, so nothing is told then.
func rolledOut(m missed, id inventory.EntityID) (inventory.Change, bool) {
	newest, previous, revision := twoNewest(m.model, id)
	if previous.IsZero() ||
		!m.at(newest, kube.AttrCreated).After(
			m.at(previous, kube.AttrCreated)) {
		return inventory.Change{}, false
	}
	at, ok := m.unseen(newest, kube.AttrCreated)
	if !ok || len(m.model.Changes(id, at.Add(-releaseSlack))) > 0 {
		return inventory.Change{}, false
	}
	change := inventory.Change{At: at, Revision: strconv.Itoa(revision),
		App: deployedAt(m, id, at)}
	if m.diff != nil {
		change.Fields, _ = m.diff(previous, newest)
	}
	if len(change.Fields) == 0 {
		change.Fields = releaseFields(m.model, previous, newest)
	}
	return change, true
}

// helmWait is the longest between Helm storing a revision and the
// workloads it applies getting their new template: its hooks run first.
const helmWait = 5 * time.Minute

// deployedAt names the Helm release that made the change of id at at: the
// one that deploys id and stored its latest revision just before.
func deployedAt(m missed, id inventory.EntityID, at time.Time) string {
	for _, release := range m.model.Related(
		id, inventory.DeployedBy, inventory.Outgoing) {
		stored := m.at(release, kube.AttrHelmRevisionCreated)
		if release.Kind != kube.KindHelmRelease || stored.IsZero() ||
			at.Before(stored.Add(-releaseSlack)) ||
			at.Sub(stored) > helmWait {
			continue
		}
		return "helm/" + release.Namespace + "/" + release.Name
	}
	return ""
}

// releaseRecords are the kinds that hold one release of a workload.
var releaseRecords = map[inventory.Kind]bool{
	kube.KindReplicaSet: true, kube.KindControllerRevision: true}

// twoNewest are a workload's release records with the two highest
// revisions; previous is zero when it has fewer than two.
func twoNewest(
	model inventory.Reader, id inventory.EntityID,
) (newest, previous inventory.EntityID, revision int) {
	second := 0
	for _, set := range model.Related(
		id, inventory.OwnedBy, inventory.Incoming) {
		n, err := strconv.Atoi(textOf(model, set, kube.AttrRevision))
		switch {
		case !releaseRecords[set.Kind] || err != nil:
		case n > revision:
			previous, second = newest, revision
			newest, revision = set, n
		case n > second:
			previous, second = set, n
		}
	}
	return newest, previous, revision
}

// releaseFields says what a release changed when its templates cannot be
// compared: nothing but a restart, else what templateFields can tell.
func releaseFields(
	model inventory.Reader, before, after inventory.EntityID,
) []inventory.FieldChange {
	if samePods(model, before, after) {
		return []inventory.FieldChange{{Path: "template.restartedAt"}}
	}
	return templateFields(model, before, after)
}

// samePods reports two releases that run the same pods: the newer one
// only restarted them.
func samePods(model inventory.Reader, a, b inventory.EntityID) bool {
	content := textOf(model, a, kube.AttrTemplateContent)
	return content != "" &&
		content == textOf(model, b, kube.AttrTemplateContent)
}

// templateFields says what differs between two releases: the image when
// exactly one was replaced, else the template as a whole.
func templateFields(
	model inventory.Reader, before, after inventory.EntityID,
) []inventory.FieldChange {
	left, added := difference(
		textOf(model, before, kube.AttrTemplateImages),
		textOf(model, after, kube.AttrTemplateImages))
	if len(left) == 1 && len(added) == 1 {
		return []inventory.FieldChange{{Path: "containers[].image",
			Before: left[0], After: added[0]}}
	}
	return []inventory.FieldChange{{Path: "spec.template",
		Before: before.Name, After: after.Name}}
}

// difference is the lines only a has and the lines only b has.
func difference(a, b string) (onlyA, onlyB []string) {
	return linesWithout(a, b), linesWithout(b, a)
}

func linesWithout(text, other string) []string {
	skip := map[string]bool{"": true}
	for _, line := range strings.Split(other, "\n") {
		skip[line] = true
	}
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if !skip[line] {
			out = append(out, line)
		}
	}
	return out
}

func textOf(
	model inventory.Reader, id inventory.EntityID, name string,
) string {
	attribute, _ := model.Attribute(id, name)
	return attribute.Value.AsText()
}
