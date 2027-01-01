//go:build e2e

package scenarios

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Migrate runs the documented kubectl steps from a v2.0 install to the
// StatefulSet and returns the replica count they chose:
//
//  0. keep the Deployment and the v2.0 standby StatefulSet as YAML;
//  1. apply every object of the new manifest but the StatefulSet;
//  2. put the Deployment in replica mode on the new image, unless the
//     v2.0 standbys already did, and wait until it serves its state;
//  3. apply the StatefulSet and scale it to as many Pods as ran before;
//  4. wait until every replica copied the state and is ready;
//  5. delete the Deployment, then the v2.0 standby StatefulSet, each time
//     waiting until a ready StatefulSet Pod holds the Lease;
//  6. delete the v2.0 standby Service, NetworkPolicy and disks, and label
//     the Deployment's disk retired; it is kept for a rollback.
func (m *migration) Migrate() int32 {
	m.s.T.Helper()
	backup := m.s.Kubectl("get", "deployment/"+legacyName,
		"statefulset/"+legacyStandby, "-n", kwatchNamespace,
		"--ignore-not-found", "-o", "yaml")
	m.s.Must(os.WriteFile(filepath.Join(m.dir, "backup.yaml"), backup,
		0o600))
	m.kubectl("apply", "-f", m.candidateWithout("StatefulSet"))
	if !m.legacyServesReplicas() {
		m.seatLegacy()
	}
	replicas := m.legacyStandbys() + 1
	m.kubectl("apply", "-f", m.manifest)
	m.s.Must(m.setOptions(m.s.Ctx, "statefulset/"+kwatchStatefulSet))
	m.kubectl("scale", "statefulset", kwatchStatefulSet, "-n",
		kwatchNamespace, fmt.Sprintf("--replicas=%d", replicas))
	m.s.WaitForKwatchReplicas(replicas)
	m.retireLegacy()
	m.kubectl("delete", "service/"+legacyStandby,
		"networkpolicy/"+legacyStandby, "-n", kwatchNamespace,
		"--ignore-not-found")
	m.s.Must(m.deleteClaims(m.s.Ctx, isLegacyStandbyClaim))
	m.kubectl("label", "pvc", legacyClaim, "-n", kwatchNamespace,
		retiredLabel+"="+retiredStamp(), "--overwrite")
	return replicas
}

// legacyServesReplicas reports whether the Deployment already runs in
// replica mode, as the v2.0 standby patch puts it.
func (m *migration) legacyServesReplicas() bool {
	m.s.T.Helper()
	deployment, err := m.s.Env.Client.AppsV1().Deployments(
		kwatchNamespace).Get(m.s.Ctx, legacyName, metav1.GetOptions{})
	m.s.Must(err)
	container := kwatchContainer(deployment.Spec.Template.Spec.Containers)
	if container == nil {
		return false
	}
	return slices.ContainsFunc(container.Env, func(env corev1.EnvVar) bool {
		return env.Name == "KWATCH_STANDBYS"
	})
}

// legacyStandbys is the replica count of the v2.0 standby StatefulSet, 0
// when there is none.
func (m *migration) legacyStandbys() int32 {
	m.s.T.Helper()
	set, err := m.s.Env.Client.AppsV1().StatefulSets(kwatchNamespace).Get(
		m.s.Ctx, legacyStandby, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return 0
	}
	m.s.Must(err)
	if set.Spec.Replicas == nil {
		return 1
	}
	return *set.Spec.Replicas
}

// seatLegacy puts the Deployment in replica mode on the new image, so it
// serves its state to the StatefulSet, and waits until its new Pod holds
// the Lease and the Lease names a replica term.
func (m *migration) seatLegacy() {
	m.s.T.Helper()
	m.kubectl("patch", "deployment", legacyName, "-n", kwatchNamespace,
		"--patch-file", m.writeSeatPatch())
	m.kubectl("rollout", "status", "deployment/"+legacyName, "-n",
		kwatchNamespace, "--timeout=10m")
	m.waitForHolderOwnedBy("ReplicaSet", "")
	m.waitForTerm()
}

// retireLegacy deletes the Deployment, then the v2.0 standby StatefulSet
// when there is one. Each delete waits for its Pods, which hand the Lease
// over when they lead.
func (m *migration) retireLegacy() {
	m.s.T.Helper()
	m.kubectl("delete", "deployment", legacyName, "-n", kwatchNamespace,
		"--cascade=foreground", "--timeout=5m")
	m.waitForHolderOwnedBy("StatefulSet", "")
	if m.legacyStandbys() > 0 {
		m.kubectl("delete", "statefulset", legacyStandby, "-n",
			kwatchNamespace, "--cascade=foreground", "--timeout=5m")
	}
	m.waitForHolderOwnedBy("StatefulSet", kwatchStatefulSet)
}

// MoveLeadToLegacyStandby makes the v2.0 standby lead, as on a cluster
// where the Deployment's Pod was replaced once: the migration must not
// assume the Deployment leads.
func (m *migration) MoveLeadToLegacyStandby() {
	m.s.T.Helper()
	m.s.waitForMetric(replicaWait, func(v float64) bool { return v >= 1 },
		syncedStandbysMetric)
	_, holder := m.s.DeleteLeaderForStandby()
	if holder.Name != legacyStandby+"-0" {
		m.s.T.Fatalf("%s took the Lease, want %s-0",
			holder.Name, legacyStandby)
	}
	m.waitForHolderOwnedBy("StatefulSet", legacyStandby)
}

// ExpectMigrated checks what the steps left: every replica of the
// StatefulSet ready and one holding the Lease, no v2.0 workload or
// object, and the Deployment's disk kept with its retired label.
func (m *migration) ExpectMigrated(replicas int32) {
	m.s.T.Helper()
	s := m.s
	s.WaitForKwatchReplicas(replicas)
	m.waitForHolderOwnedBy("StatefulSet", kwatchStatefulSet)
	s.ExpectRoleLabels()
	apps := s.Env.Client.AppsV1()
	core := s.Env.Client.CoreV1()
	_, err := apps.Deployments(kwatchNamespace).Get(
		s.Ctx, legacyName, metav1.GetOptions{})
	m.expectGone("Deployment "+legacyName, err)
	_, err = apps.StatefulSets(kwatchNamespace).Get(
		s.Ctx, legacyStandby, metav1.GetOptions{})
	m.expectGone("StatefulSet "+legacyStandby, err)
	_, err = core.Services(kwatchNamespace).Get(
		s.Ctx, legacyStandby, metav1.GetOptions{})
	m.expectGone("Service "+legacyStandby, err)
	_, err = s.Env.Client.NetworkingV1().NetworkPolicies(kwatchNamespace).
		Get(s.Ctx, legacyStandby, metav1.GetOptions{})
	m.expectGone("NetworkPolicy "+legacyStandby, err)
	claim, err := core.PersistentVolumeClaims(kwatchNamespace).Get(
		s.Ctx, legacyClaim, metav1.GetOptions{})
	s.Must(err)
	if claim.Labels[retiredLabel] == "" {
		s.T.Fatalf("claim %s has no %s label", legacyClaim, retiredLabel)
	}
}

func (m *migration) expectGone(what string, err error) {
	m.s.T.Helper()
	if !apierrors.IsNotFound(err) {
		m.s.T.Fatalf("%s is still there after the migration (%v)", what, err)
	}
}

// restore puts back the install the other scenarios expect, whether the
// migration finished or stopped half way: no v2.0 workload, object or
// disk, and the candidate StatefulSet with one replica holding the Lease.
func (m *migration) restore() {
	ctx, cancel := context.WithTimeout(
		context.Background(), 2*migrationWait)
	defer cancel()
	if err := m.restoreInstall(ctx); err != nil {
		m.s.T.Errorf("restore the Kwatch install: %v", err)
	}
}

func (m *migration) restoreInstall(ctx context.Context) error {
	err := m.run(ctx, "delete", "deployment/"+legacyName,
		"statefulset/"+legacyStandby, "service/"+legacyStandby,
		"networkpolicy/"+legacyStandby, "-n", kwatchNamespace,
		"--ignore-not-found", "--cascade=foreground", "--timeout=5m")
	if err == nil && !m.statefulSetLeads(ctx) {
		// The holder was a v2.0 Pod, now gone: a fresh Lease lets
		// kwatch-0 take it at once instead of waiting for a copy.
		err = m.run(ctx, "delete", "lease", leaderLease, "-n",
			kwatchNamespace, "--ignore-not-found")
	}
	if err == nil {
		err = m.run(ctx, "apply", "-f", m.manifest)
	}
	if err == nil {
		err = m.setOptions(ctx, "statefulset/"+kwatchStatefulSet)
	}
	if err == nil {
		err = m.s.scaleKwatch(ctx, 1)
	}
	if err == nil {
		err = m.s.Env.WaitForStatefulSet(
			ctx, kwatchNamespace, kwatchStatefulSet, 1)
	}
	if err == nil {
		err = m.s.waitForHolder(ctx, kwatchPodName(0))
	}
	if err == nil {
		err = m.deleteClaims(ctx, isLegacyClaim)
	}
	if err == nil {
		err = m.s.deleteStandbyClaims(ctx)
	}
	if err == nil {
		err = m.s.Env.AssertHealthy(ctx)
	}
	return err
}

// statefulSetLeads reports whether a Pod of the candidate StatefulSet
// holds the Lease.
func (m *migration) statefulSetLeads(ctx context.Context) bool {
	pod, err := m.holderPod(ctx)
	if err != nil {
		return false
	}
	ref := metav1.GetControllerOf(pod)
	return ref != nil && ref.Kind == "StatefulSet" &&
		ref.Name == kwatchStatefulSet
}
