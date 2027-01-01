package dashboard

import (
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestAskTellsTheSettingAskedFor(t *testing.T) {
	s := askServer(t, rulesOnly())
	tm := askModel(t)
	pod := inventory.CoreID(kube.KindPod, "shop", "web-1-x")
	service := inventory.CoreID(kube.KindService, "shop", "web")
	ingress := inventory.CoreID(kube.KindIngress, "shop", "web")
	secret := inventory.CoreID(kube.KindSecret, "shop", "web-tls")
	claim := inventory.CoreID(kube.KindPVC, "shop", "web-data")
	tm.observe(service, map[string]inventory.Value{
		kube.AttrSelector: inventory.Text("app=web")})
	tm.observe(ingress, nil)
	tm.relate(ingress, inventory.RoutesTo, service)
	tm.relate(ingress, inventory.References, secret)
	tm.observe(secret, map[string]inventory.Value{
		kube.AttrCertExpiry: inventory.Time(
			time.Date(2099, 3, 4, 0, 0, 0, 0, time.UTC))})
	tm.relate(pod, inventory.Mounts, claim)
	tm.observe(claim, map[string]inventory.Value{
		kube.AttrVolumeUsedPct: inventory.Number(71)})
	tm.relate(pod, inventory.References,
		inventory.CoreID(kube.KindAccount, "shop", "web-sa"))
	tm.observe(inventory.CoreID(kube.KindContainer, "shop", "web-1-x/app"),
		map[string]inventory.Value{
			kube.AttrMemoryLimit: inventory.Number(256 << 20),
			kube.AttrCPUReq:      inventory.Number(200),
			kube.AttrRunsAs: inventory.Text(
				"user 1000 and no fsGroup")})
	s.SetModel(tm.m)
	for q, want := range map[string]string{
		"when does the web cert expire": "web-tls ends on 4 Mar 2099",
		"cache tls certificate ok?":     "sees no certificate it uses",
		"web resource limits": "memory request not set, " +
			"limit 256 MiB; CPU request 200m, limit not set",
		"which service account does web use": "service account web-sa",
		"is web running as root":             "runs as user 1000",
		"web network policy":                 "no network policy selects its pods",
		"web pvc":                            "volume claim web-data (71% full)",
	} {
		if got := askQuestion(t, s, q); !strings.Contains(got.Answer, want) {
			t.Errorf("%q: %q, want %q", q, got.Answer, want)
		}
	}
}
