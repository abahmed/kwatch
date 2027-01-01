package dashboard

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

const missingRef = "registry.example.com/web:1.8.2"

// notFoundEvent is the kubelet's Failed event of a tag the registry
// does not have.
const notFoundEvent = "Failed to pull image \"" + missingRef + "\": " +
	"rpc error: code = NotFound desc = failed to pull and unpack " +
	"image \"" + missingRef + "\": failed to resolve reference \"" +
	missingRef + "\": " + missingRef + ": not found"

// builderCase is a builder Deployment whose pod cannot pull an image
// tag the registry does not have, blamed for two failing callers.
func builderCase(pullError string) (IncidentDetail, incident.Incident) {
	p := summaryIncident()
	p.Root = inventory.CoreID(kube.KindDeployment, "shop", "web-builder")
	p.Cause = &rootcause.CauseRecord{Root: p.Root, Score: 0.9,
		Rule:    "called-service-backends-failing",
		Summary: "deployment web-builder explains 3 failures"}
	own := kube.ContainerID("shop", "web-builder-7f-a", "app")
	add := func(f detection.Finding) {
		if p.Members == nil {
			p.Members = map[detection.Key]detection.Finding{}
		}
		p.Members[f.Key()] = f
	}
	add(detection.Finding{Entity: own, Reason: "ImagePullBackOff",
		Mode: detection.ModeImagePull, Evidence: []detection.Evidence{
			{Label: detection.EvidencePullError, Value: pullError}}})
	for _, name := range []string{"api-1", "api-2"} {
		add(detection.Finding{Reason: "CrashLoopBackOff",
			Entity: kube.ContainerID("shop", name, "fetch")})
	}
	d := toDetail(p)
	d.RootCause = p.Cause.Summary
	return d, p
}

// The "Why?" of a builder whose own pod's registry has no such tag
// says so, names the tag, and still counts what it fails; never only
// "the common cause of 3 failing objects".
func TestCauseSentenceSaysTheTagIsNotInTheRegistry(t *testing.T) {
	d, p := builderCase(notFoundEvent)

	why := whyText(&d, p)

	assert.Equal(t, "Image web:1.8.2 is not in its registry "+
		"(registry.example.com answers “not found”), so deployment "+
		"web-builder can't start its pods. It is the common cause of 3 "+
		"failing objects.", why.Text)
	assert.Equal(t, "high", why.Confidence)
}

// Another pull answer proves no missing tag: the common cause stays.
func TestCauseSentenceNeedsTheRegistrysNotFound(t *testing.T) {
	d, p := builderCase("Failed to pull image \"" + missingRef +
		"\": unauthorized: authentication required")

	assert.Equal(t, "The deployment web-builder is the common cause of "+
		"3 failing objects.", whyText(&d, p).Text)
}

// A missing tag of another workload is no proof about this cause.
func TestCauseSentenceIgnoresAnotherWorkloadsMissingTag(t *testing.T) {
	d, p := builderCase(notFoundEvent)
	for k, f := range p.Members {
		if f.Mode == detection.ModeImagePull {
			delete(p.Members, k)
			f.Entity = kube.ContainerID("shop", "other-9c-a", "app")
			p.Members[f.Key()] = f
		}
	}

	assert.Equal(t, "The deployment web-builder is the common cause of "+
		"3 failing objects.", whyText(&d, p).Text)
}
