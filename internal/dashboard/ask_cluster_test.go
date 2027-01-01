package dashboard

import (
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestAskAboutTheWholeCluster(t *testing.T) {
	s := askServer(t, rulesOnly())
	tm := askModel(t)
	for _, name := range []string{"shop", "data"} {
		tm.observe(inventory.CoreID(kube.KindNamespace, "", name), nil)
	}
	tm.observe(inventory.CoreID(kube.KindSecret, "shop", "web-tls"),
		map[string]inventory.Value{kube.AttrCertExpiry: inventory.Time(
			time.Date(2031, 5, 4, 0, 0, 0, 0, time.UTC))})
	tm.observe(inventory.CoreID(kube.KindPVC, "data", "cache-0"),
		map[string]inventory.Value{
			kube.AttrVolumeUsedPct: inventory.Number(91)})
	tm.observe(inventory.CoreID(kube.KindContainer, "shop", "api-1-x/app"),
		map[string]inventory.Value{kube.AttrRestarts: inventory.Number(7)})
	tm.observe(inventory.CoreID(kube.KindCronJob, "shop", "report"),
		map[string]inventory.Value{kube.AttrSuspended: inventory.Bool(true)})
	tm.observe(kube.APIServer, map[string]inventory.Value{
		kube.AttrServerVersion: inventory.Text("v1.33.1")})
	pod := inventory.CoreID(kube.KindPod, "shop", "bad-1-x")
	tm.observe(pod, map[string]inventory.Value{
		kube.AttrPhase: inventory.Text("Running")})
	bad := inventory.CoreID(kube.KindContainer, "shop", "bad-1-x/app")
	tm.relate(bad, inventory.PartOf, pod)
	tm.observe(bad, map[string]inventory.Value{
		kube.AttrReady: inventory.Bool(false)})
	s.SetModel(tm.m)
	for q, want := range map[string]string{
		"which kubernetes version of the cluster is it, cluster " +
			"version?": "The cluster runs Kubernetes v1.33.1.",
		"how many namespaces do we " +
			"have?": "2 namespaces in the cluster: data, shop.",
		"list " +
			"cronjobs": "1 cronjob in the cluster: shop/report.",
		"which cronjobs are " +
			"suspended": "Suspended: shop/report.",
		"which certificates expire " +
			"soon?": "Certificates, first to end: shop/web-tls ends on 4 May 2031.",
		"which volumes are almost " +
			"full": "Volumes, fullest first: data/cache-0 91% full.",
		"which pods restarted " +
			"most": "Most restarts: shop/api-1-x/app 7.",
		"how many secrets are " +
			"there": "1 secret in the cluster.",
	} {
		if got := askQuestion(t, s, q); !got.Sure || got.Answer != want {
			t.Errorf("%q: %q, want %q", q, got.Answer, want)
		}
	}
	if got := askQuestion(t, s, "how many pods are running"); !strings.Contains(
		got.Answer, "Of the running, 1 with a container not ready.") {
		t.Errorf("pods: %q", got.Answer)
	}
	for _, q := range []string{"which deployments changed",
		"why do pods restart", "which services are affected"} {
		if got := askQuestion(t, s, q); strings.Contains(got.Answer,
			" in the cluster: ") {
			t.Errorf("%q: %q", q, got.Answer)
		}
	}
}
