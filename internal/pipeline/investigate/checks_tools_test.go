package investigate

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var (
	toolPod  = inventory.CoreID(kube.KindPod, "shop", "api-1")
	toolCert = inventory.NewEntityID("cert-manager.io", "certificate",
		"shop", "api-tls")
	toolSecret = inventory.CoreID(kube.KindSecret, "shop", "api-tls")
)

func toolCondition(status string) map[string]inventory.Value {
	return map[string]inventory.Value{
		kube.AttrCustom:            inventory.Bool(true),
		kube.AttrKindName:          text("Certificate"),
		kube.ConditionKey("Ready"): text(status),
	}
}

// toolModel is a pod that mounts a Secret a Certificate makes.
func toolModel(
	t *testing.T, cert map[string]inventory.Value, link bool,
) *inventory.Model {
	t.Helper()
	obs := []inventory.Observation{
		observed(toolPod, map[string]inventory.Value{
			kube.AttrPhase: text("Pending")}),
		observed(toolSecret, nil),
		observed(toolCert, cert),
		related(toolPod, inventory.Mounts, toolSecret),
	}
	if link {
		obs = append(obs, related(toolCert, inventory.Produces, toolSecret))
	}
	return testModel(t, obs...)
}

func TestToolsCheckListsLinkedHealthyToolObjects(t *testing.T) {
	healthy := toolCondition("True")
	missing := string(detection.ModeMissingSecret)
	tests := []struct {
		name string
		cert map[string]inventory.Value
		link bool
		root inventory.EntityID
		mode string
		want []string
	}{
		{"ready linked certificate", healthy, true, toolPod,
			missing, []string{"cert-manager Certificate api-tls"}},
		{"image pull can come from a made pull Secret", healthy, true,
			toolPod, string(detection.ModeImagePull),
			[]string{"cert-manager Certificate api-tls"}},
		{"a crash rules nothing out", healthy, true, toolPod,
			string(detection.ModeCrashLoop), nil},
		{"an OOM kill rules nothing out", healthy, true, toolPod,
			string(detection.ModeOOMKilled), nil},
		{"a pending pod rules nothing out", healthy, true, toolPod,
			"Pending", nil},
		{"not ready is not fine", toolCondition("False"), true, toolPod,
			missing, nil},
		{"unknown is not fine", toolCondition("Unknown"), true, toolPod,
			missing, nil},
		{"not linked to the incident", healthy, false, toolPod, missing,
			nil},
		{"not a tool object", map[string]inventory.Value{
			kube.ConditionKey("Ready"): text("True")}, true, toolPod, missing, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			model := toolModel(t, tc.cert, tc.link)
			p := incidentOf(tc.root, finding(tc.root, tc.mode))
			s := Sources{Model: model}

			got := readTools(nil, s, p)

			var labels []string
			for _, sec := range got {
				for _, f := range sec.Facts {
					labels = append(labels, f.Label)
					if f.Value != "Ready" {
						t.Errorf("value = %q", f.Value)
					}
				}
			}
			if len(labels) != len(tc.want) ||
				(len(tc.want) > 0 && labels[0] != tc.want[0]) {
				t.Fatalf("labels = %v, want %v", labels, tc.want)
			}
			if applies := hasHealthyTools(p, model); applies !=
				(len(tc.want) > 0) {
				t.Errorf("applies = %v", applies)
			}
		})
	}
}

func TestToolsCheckIsBounded(t *testing.T) {
	obs := []inventory.Observation{observed(toolPod, nil)}
	var secrets []inventory.EntityID
	for i := range 9 {
		name := "tls-" + string(rune('a'+i))
		secret := inventory.CoreID(kube.KindSecret, "shop", name)
		cert := inventory.NewEntityID("cert-manager.io", "certificate",
			"shop", name)
		obs = append(obs, observed(secret, nil),
			observed(cert, toolCondition("True")),
			related(cert, inventory.Produces, secret))
		secrets = append(secrets, secret)
	}
	obs = append(obs, related(toolPod, inventory.Mounts, secrets...))
	p := incidentOf(toolPod, finding(toolPod, string(detection.ModeMissingSecret)))

	got := healthyTools(testModel(t, obs...), p)

	if len(got) != maxHealthyTools {
		t.Fatalf("listed %d tool objects, want %d", len(got),
			maxHealthyTools)
	}
}

func TestToolsCheckIsRegistered(t *testing.T) {
	model := toolModel(t, toolCondition("True"), true)
	p := incidentOf(toolPod, finding(toolPod, string(detection.ModeMissingSecret)))
	for _, c := range applicable(p, model) {
		if c.name == incident.CheckTools {
			return
		}
	}
	t.Fatal("the tools check does not apply to an incident with a " +
		"healthy linked tool object")
}
