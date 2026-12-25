package kube

import (
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Attribution is who made a change, as part of which release, and when
// the API server recorded it.
type Attribution struct {
	Actor    string
	App      string
	Revision string
	// Cause is the kubernetes.io/change-cause annotation, when set.
	Cause string
	// Repo and Commit are where the change was built from, when CI or
	// a GitOps tool recorded it (change_source.go).
	Repo   string
	Commit string
	// At is the API server time of the write, or zero when unknown.
	At time.Time
}

// changeCauseAnnotation is the standard annotation kubectl records with
// --record and people set by hand to say why an object changed; kubectl
// rollout history shows it as CHANGE-CAUSE.
const changeCauseAnnotation = "kubernetes.io/change-cause"

// apiTimeSkew is how far an API server time may lie ahead of the receive
// time before it is treated as clock skew and ignored.
const apiTimeSkew = 2 * time.Second

// apiTimeMaxAge bounds how old a managed-fields time may be for the
// change just received. An older time belongs to an earlier write by the
// same manager, so the receive time is closer to the truth.
const apiTimeMaxAge = 5 * time.Minute

// Attribute describes the write that produced obj. created selects the
// creation timestamp as the API server time.
func Attribute(obj any, created bool) Attribution {
	meta, ok := obj.(metav1.Object)
	if !ok {
		return Attribution{}
	}
	actor := SpecManager(meta)
	if actor == "" {
		actor = Actor(meta)
	}
	out := Attribution{
		Actor: actor, App: GitOpsApp(meta), Revision: Revision(obj),
		Cause: evidenceText(meta.GetAnnotations()[changeCauseAnnotation]),
	}
	if created && out.Cause == "" {
		out.Cause = restoredBy(meta)
	}
	out.Repo, out.Commit = changeSource(obj)
	if created {
		out.At = meta.GetCreationTimestamp().Time
	} else {
		out.At = latestSpecTime(meta)
	}
	return out
}

// changeTime picks the API server time when it is plausible for a change
// received at receivedAt, and receivedAt otherwise.
func changeTime(apiTime, receivedAt time.Time) time.Time {
	if apiTime.IsZero() || apiTime.After(receivedAt.Add(apiTimeSkew)) ||
		receivedAt.Sub(apiTime) > apiTimeMaxAge {
		return receivedAt
	}
	return apiTime
}

func latestSpecTime(meta metav1.Object) time.Time {
	entries := meta.GetManagedFields()
	if index := latestSpecWrite(entries); index >= 0 {
		return entries[index].Time.Time
	}
	return time.Time{}
}

// Labels Velero puts on every object it restores. They stay on the
// object for good, so they say how it came to exist, never who wrote a
// later change: only a creation is attributed by them.
const (
	veleroRestoreLabel = "velero.io/restore-name"
	veleroBackupLabel  = "velero.io/backup-name"
)

// restoredBy words how a Velero restore made meta, or returns "" when
// meta does not carry its restore label.
func restoredBy(meta metav1.Object) string {
	labels := meta.GetLabels()
	restore := labels[veleroRestoreLabel]
	if restore == "" {
		return ""
	}
	out := "restored by Velero restore " + evidenceText(restore)
	if backup := labels[veleroBackupLabel]; backup != "" {
		out += " from backup " + evidenceText(backup)
	}
	return out
}

// GitOps markers, from the tools' documented labels and annotations.
const (
	argoInstanceLabel   = "argocd.argoproj.io/instance"
	argoTrackingID      = "argocd.argoproj.io/tracking-id"
	fluxKustomizeLabel  = "kustomize.toolkit.fluxcd.io/name"
	fluxHelmLabel       = "helm.toolkit.fluxcd.io/name"
	helmReleaseName     = "meta.helm.sh/release-name"
	helmReleaseSpace    = "meta.helm.sh/release-namespace"
	helmChartLabel      = "helm.sh/chart"
	deploymentRevision  = "deployment.kubernetes.io/revision"
	daemonSetGeneration = "deprecated.daemonset.template.generation"
)

// gitOpsMarker maps one label or annotation to the tool that set it.
type gitOpsMarker struct {
	key  string
	tool string
}

// gitOpsMarkers are checked in order; the first present one wins. A
// GitOps controller is named before Helm because it usually renders the
// Helm chart itself.
var gitOpsMarkers = []gitOpsMarker{
	{argoInstanceLabel, "argocd"},
	{argoTrackingID, "argocd"},
	{fluxKustomizeLabel, "flux"},
	{fluxHelmLabel, "flux"},
	{helmReleaseName, "helm"},
	// The chart label is "chart-version", not a release: rendered with
	// "helm template", there is no release to roll back.
	{helmChartLabel, "helm-chart"},
}

// GitOpsApp names the application that deploys meta, such as
// "argocd/shop", "flux/apps", "helm/api" (a Helm release; "helm/ops/api"
// when the release lives in another namespace than meta) or
// "helm-chart/api-1.2.0" (only a chart label), or returns "".
func GitOpsApp(meta metav1.Object) string {
	labels, annotations := meta.GetLabels(), meta.GetAnnotations()
	for _, marker := range gitOpsMarkers {
		value := labels[marker.key]
		if value == "" {
			value = annotations[marker.key]
		}
		if value == "" {
			continue
		}
		if marker.key == argoTrackingID {
			// The tracking ID is "app:group/kind:namespace/name".
			value, _, _ = strings.Cut(value, ":")
		}
		if marker.key == helmReleaseName {
			space := annotations[helmReleaseSpace]
			if space != "" && space != meta.GetNamespace() {
				value = space + "/" + value
			}
		}
		return marker.tool + "/" + value
	}
	return ""
}

// Revision returns the object's revision: the Deployment or DaemonSet
// revision, the StatefulSet update revision, a ConfigMap or Secret data
// hash, or the generation. It is empty when none is known.
func Revision(obj any) string {
	switch typed := obj.(type) {
	case *appsv1.StatefulSet:
		if typed.Status.UpdateRevision != "" {
			return typed.Status.UpdateRevision
		}
	case *appsv1.ControllerRevision:
		return strconv.FormatInt(typed.Revision, 10)
	case *corev1.ConfigMap:
		return mapDigest(configMapDigests(typed))
	case *corev1.Secret:
		return mapDigest(digests(typed.Data))
	}
	meta, ok := obj.(metav1.Object)
	if !ok {
		return ""
	}
	for _, key := range []string{deploymentRevision, daemonSetGeneration} {
		if value := meta.GetAnnotations()[key]; value != "" {
			return value
		}
	}
	if generation := meta.GetGeneration(); generation > 0 {
		return "generation " + strconv.FormatInt(generation, 10)
	}
	return ""
}

// attributedChange builds the change for obj received at receivedAt.
func attributedChange(
	obj any, created bool, receivedAt time.Time,
	fields []inventory.FieldChange,
) inventory.Change {
	who := Attribute(obj, created)
	return inventory.Change{
		At: changeTime(who.At, receivedAt), Observed: receivedAt,
		Actor: who.Actor, App: who.App, Revision: who.Revision,
		Cause: who.Cause, Repo: who.Repo, Commit: who.Commit,
		Created: created, Fields: fields,
	}
}

// attributedEdit is attributedChange for an edit of old into new. The
// API server records no write for some edits (kubectl scale, a patch
// that only removes a key): the latest entry is then that of an earlier
// write, whose time and author are not this edit's.
func attributedEdit(
	old, new any, receivedAt time.Time, fields []inventory.FieldChange,
) inventory.Change {
	change := attributedChange(new, false, receivedAt, fields)
	switch old.(type) {
	case *corev1.ConfigMap, *corev1.Secret:
		change.Was = Revision(old)
	}
	before, wasObject := old.(metav1.Object)
	after, isObject := new.(metav1.Object)
	if !wasObject || !isObject {
		return change
	}
	last := latestSpecTime(after)
	if last.IsZero() || last.After(latestSpecTime(before)) ||
		receivedAt.Sub(last) <= apiTimeSkew {
		return change
	}
	change.At, change.Actor = receivedAt, ""
	return change
}
