//go:build e2e

package scenarios

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"

	"github.com/abahmed/kwatch/test/e2e/harness"
)

// The migration scenarios replace the install with the previous release
// (v2.0: a Deployment, alone or with the kwatch-standby StatefulSet), let
// it announce an incident, then run the documented kubectl steps that move
// it to this release's StatefulSet. Whatever happens, the test ends with
// the candidate install back (see restore).
const (
	legacyName     = "kwatch"         // the v2.0 Deployment
	legacyStandby  = "kwatch-standby" // the v2.0 standby StatefulSet
	legacyClaim    = "kwatch-data"
	retiredLabel   = "kwatch.dev/retired-at"
	replicaCA      = "kwatch-replica-ca"
	termAnnotation = "kwatch.dev/replica-term"
	// migrationWait bounds one step: a rollout, a copy or a handover.
	migrationWait = 10 * time.Minute
)

// migration is one migration scenario's files and what the run set on
// Kwatch.
type migration struct {
	s        *Scenario
	manifest string // candidate deploy.yaml, image rewritten
	patch    string // candidate legacy-deployment-patch.yaml
	previous string // the previous release's manifests
	dir      string // derived manifests
	options  testOptions
}

// StartMigration skips unless the run provides the previous release,
// notes what the run set on Kwatch and makes sure the candidate install
// is back when the test ends.
func (s *Scenario) StartMigration() *migration {
	s.T.Helper()
	c := s.Env.Config
	if c.Manifest == "" || c.LegacyPatch == "" ||
		c.PreviousManifests == "" || c.PreviousImage == "" {
		s.T.Skip("set KWATCH_V2_ROOT or KWATCH_V2_REF for " +
			"scripts/test-kind-scenarios.sh to run the migrations")
	}
	m := &migration{s: s, manifest: c.Manifest, patch: c.LegacyPatch,
		previous: c.PreviousManifests, dir: s.T.TempDir()}
	docs, err := readManifest(m.manifest)
	s.Must(err)
	declared, err := manifestStatefulSet(docs)
	s.Must(err)
	live, err := s.Env.Client.AppsV1().StatefulSets(kwatchNamespace).Get(
		s.Ctx, kwatchStatefulSet, metav1.GetOptions{})
	s.Must(err)
	m.options = liveTestOptions(live, declared)
	s.T.Cleanup(m.restore)
	return m
}

func (m *migration) run(ctx context.Context, args ...string) error {
	_, err := m.s.Env.Kubectl(ctx, args...)
	return err
}

func (m *migration) kubectl(args ...string) {
	m.s.T.Helper()
	m.s.Must(m.run(m.s.Ctx, args...))
}

func (m *migration) setOptions(ctx context.Context, target string) error {
	commands, err := optionCommands(target, kwatchNamespace, m.options)
	for _, command := range commands {
		if err == nil {
			err = m.run(ctx, command...)
		}
	}
	return err
}

// candidateWithout writes the candidate manifest without the documents
// of the kinds and returns its path.
func (m *migration) candidateWithout(kinds ...string) string {
	m.s.T.Helper()
	docs, err := readManifest(m.manifest)
	m.s.Must(err)
	name := "without-" + strings.Join(kinds, "-") + ".yaml"
	path, err := writeManifest(m.dir, name, docs,
		func(doc manifestDoc) bool { return !slices.Contains(kinds, doc.Kind) })
	m.s.Must(err)
	return path
}

// InstallPrevious replaces the install with the previous release from its
// manifests: the Deployment alone, or with the standby StatefulSet the
// way its documentation adds it. It waits until the Deployment's Pod
// holds the Lease and every Pod is ready.
func (m *migration) InstallPrevious(standby bool) {
	m.s.T.Helper()
	m.removeInstall()
	previous := func(name string) string {
		return filepath.Join(m.previous, name)
	}
	m.kubectl("apply", "-f", previous("deploy.yaml"))
	targets := []string{"deployment/" + legacyName}
	if standby {
		m.kubectl("apply", "-f", previous("standby.yaml"))
		m.kubectl("patch", "deployment", legacyName, "-n",
			kwatchNamespace, "--patch-file", previous("standby-patch.yaml"))
		targets = append(targets, "statefulset/"+legacyStandby)
	}
	for _, target := range targets {
		m.s.Must(m.setOptions(m.s.Ctx, target))
	}
	m.waitForLegacy(standby)
	m.waitForHolderOwnedBy("ReplicaSet", "")
}

// removeInstall deletes the candidate install but its namespace and
// Secrets, which hold the config and keys kwatch keeps, then its disks,
// replica CA and Lease, so the previous release starts as on a cluster
// that never ran this one.
func (m *migration) removeInstall() {
	m.s.T.Helper()
	m.kubectl("delete", "statefulset", kwatchStatefulSet, "-n",
		kwatchNamespace, "--ignore-not-found", "--cascade=foreground",
		"--timeout=5m")
	m.kubectl("delete", "-f", m.candidateWithout("Namespace", "Secret"),
		"--ignore-not-found", "--timeout=5m")
	m.s.Must(m.deleteClaims(m.s.Ctx, isAnyKwatchClaim))
	m.kubectl("delete", "secret/"+replicaCA, "lease/"+leaderLease,
		"-n", kwatchNamespace, "--ignore-not-found")
}

// waitForLegacy waits until the previous release's Deployment, and its
// standby StatefulSet when there is one, run ready Pods.
func (m *migration) waitForLegacy(standby bool) {
	m.s.T.Helper()
	ctx, cancel := context.WithTimeout(m.s.Ctx, migrationWait)
	defer cancel()
	m.s.Must(m.s.Env.WaitForDeployment(ctx, kwatchNamespace, legacyName))
	if standby {
		m.s.Must(m.s.Env.WaitForStatefulSet(
			ctx, kwatchNamespace, legacyStandby, 1))
	}
}

// waitForHolderOwnedBy waits until the Lease holder is a ready Pod whose
// controller has the kind, and the name unless name is empty.
func (m *migration) waitForHolderOwnedBy(kind, name string) {
	m.s.T.Helper()
	ctx, cancel := context.WithTimeout(m.s.Ctx, migrationWait)
	defer cancel()
	last := ""
	err := wait.PollUntilContextCancel(ctx, time.Second, true,
		func(ctx context.Context) (bool, error) {
			pod, err := m.holderPod(ctx)
			if err != nil {
				return false, nil
			}
			last = pod.Name
			ref := metav1.GetControllerOf(pod)
			return ref != nil && ref.Kind == kind &&
				(name == "" || ref.Name == name) && podReady(pod), nil
		})
	if err != nil {
		m.s.T.Fatalf("Lease holder %q is not a ready Pod of %s %s: %v",
			last, kind, name, err)
	}
}

func (m *migration) holderPod(ctx context.Context) (*corev1.Pod, error) {
	holder, err := m.s.Env.ReadLeaseHolder(ctx, kwatchNamespace, leaderLease)
	if err != nil {
		return nil, err
	}
	return m.s.Env.Client.CoreV1().Pods(kwatchNamespace).Get(
		ctx, holder.Name, metav1.GetOptions{})
}

// waitForTerm waits until the Lease names a replica term, which the
// holder writes once it serves its state to replicas.
func (m *migration) waitForTerm() {
	m.s.T.Helper()
	leases := m.s.Env.Client.CoordinationV1().Leases(kwatchNamespace)
	m.s.Must(wait.PollUntilContextTimeout(m.s.Ctx, time.Second,
		migrationWait, true, func(ctx context.Context) (bool, error) {
			lease, err := leases.Get(ctx, leaderLease, metav1.GetOptions{})
			if err != nil {
				return false, nil
			}
			term, err := strconv.ParseUint(
				lease.Annotations[termAnnotation], 10, 64)
			return err == nil && term > 0, nil
		}))
}

// deleteClaims deletes the claims in Kwatch's namespace that match and
// waits until they are gone.
func (m *migration) deleteClaims(
	ctx context.Context, match func(string) bool,
) error {
	claims := m.s.Env.Client.CoreV1().PersistentVolumeClaims(kwatchNamespace)
	return wait.PollUntilContextTimeout(ctx, time.Second, migrationWait,
		true, func(ctx context.Context) (bool, error) {
			list, err := claims.List(ctx, metav1.ListOptions{})
			if err != nil {
				return false, nil
			}
			left := 0
			for _, claim := range list.Items {
				if !match(claim.Name) {
					continue
				}
				left++
				_ = claims.Delete(ctx, claim.Name, metav1.DeleteOptions{})
			}
			return left == 0, nil
		})
}

// isAnyKwatchClaim matches the disks of every install generation: the
// StatefulSet's, the v2.0 standbys' and the v2.0 Deployment's.
func isAnyKwatchClaim(name string) bool {
	return name == legacyClaim || isLegacyStandbyClaim(name) ||
		strings.HasPrefix(name, "data-"+kwatchStatefulSet+"-")
}

func isLegacyClaim(name string) bool {
	return name == legacyClaim || isLegacyStandbyClaim(name)
}

func isLegacyStandbyClaim(name string) bool {
	return strings.HasPrefix(name, "data-"+legacyStandby+"-")
}

func podReady(pod *corev1.Pod) bool {
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.PodReady {
			return condition.Status == corev1.ConditionTrue
		}
	}
	return false
}

// writeSeatPatch writes the legacy patch with the candidate image and
// returns its path.
func (m *migration) writeSeatPatch() string {
	m.s.T.Helper()
	patch, err := legacySeatPatch(m.patch, m.s.Env.Config.KwatchImage)
	m.s.Must(err)
	path := filepath.Join(m.dir, "legacy-seat-patch.json")
	m.s.Must(os.WriteFile(path, patch, 0o600))
	return path
}

// AnnounceBeforeMigration makes the running release announce a crash loop
// of a new Deployment named name and returns what the receiver got.
func (s *Scenario) AnnounceBeforeMigration(name string) harness.DeliveryMatch {
	s.T.Helper()
	s.ClearReceiver()
	s.waitForKwatchAge(startupQuietTime)
	s.CreateDeployment(name, "crash")
	s.ExpectIncident(name, "CrashLoopBackOff", 0)
	sent := harness.DeliveryMatch{Name: name, Reason: "CrashLoopBackOff"}
	s.WaitForDeliveries(sent, 1)
	return sent
}

// retiredStamp is the UTC time as a label value can carry it.
func retiredStamp() string {
	return time.Now().UTC().Format("20060102T150405Z")
}
