package investigate

import (
	"context"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// pullFailure is an image pull a member fails: what it pulls, what
// the kubelet said and the class of that answer.
type pullFailure struct {
	member inventory.EntityID
	image  string
	said   string
	class  string
}

// pullMeanings say what a pull error class means: the report shows
// them, as "pull: image" alone says nothing to a reader.
var pullMeanings = map[string]string{
	"image":      "the image or tag is not in the registry",
	"rate-limit": "the registry is rate limiting pulls",
	"auth":       "the registry rejects the credentials",
	"server":     "the registry answers with server errors",
	"tls":        "the registry's certificate is not trusted",
	"network":    "the registry cannot be reached",
}

// pullFailureOf is the first member that fails an image pull with an
// answer kwatch can classify. Only pull failures are read: a caller's
// own error ("dial tcp 10.0.0.1:443: i/o timeout") is no registry's
// answer, even when the incident also holds a pull failure.
func pullFailureOf(
	model inventory.Reader, p incident.Incident,
) (pullFailure, bool) {
	for _, m := range sortedMembers(p) {
		if !m.Mode.Within(detection.ModeImagePull) {
			continue
		}
		for _, said := range pullTexts(model, m) {
			if class := pullClass(said); class != "" {
				return pullFailure{member: m.Entity, said: said,
					image: pullImage(model, m, said), class: class}, true
			}
		}
	}
	return pullFailure{}, false
}

// pullTexts are what the kubelet said about a failed pull, the most
// telling first: its Failed event, which holds the registry's answer,
// then the finding's error and message, then the model's message.
func pullTexts(model inventory.Reader, m detection.Finding) []string {
	var out []string
	for _, label := range []string{detection.EvidencePullError,
		detection.EvidenceError, "message"} {
		if text := evidenceValue(m, label); text != "" {
			out = append(out, text)
		}
	}
	if text := attributeText(model, m.Entity, kube.AttrMessage); text != "" {
		out = append(out, text)
	}
	return out
}

// pullImage is the image the member pulls: its finding's, else the
// model's, else the one its error names.
func pullImage(
	model inventory.Reader, m detection.Finding, said string,
) string {
	if image := evidenceValue(m, "image"); image != "" {
		return image
	}
	if image := attributeText(model, m.Entity, kube.AttrImage); image != "" {
		return image
	}
	return rootcause.MissingImage(said)
}

// readRegistry classifies the pull error of the incident's members.
func readRegistry(_ context.Context, s Sources, p incident.Incident) Result {
	pull, ok := pullFailureOf(s.Model, p)
	if !ok {
		return Result{}
	}
	return Result{Evidence: []incident.Fact{
		{Kind: incident.FactPull, Text: pull.class}}}
}

// readPullFacts adds to the registry section what fails: the image,
// the container that pulls it and the kubelet's own words.
func readPullFacts(
	_ context.Context, s Sources, p incident.Incident,
) []incident.Section {
	pull, ok := pullFailureOf(s.Model, p)
	if !ok {
		return nil
	}
	sec := newSection("")
	sec.fact("Image", pull.image)
	sec.fact(kindLabel(pull.member.Kind), pull.member.Name)
	sec.fact("Kubelet says", pull.said)
	return []incident.Section{sec.done()}
}

// kindLabel is a fact label for an object of kind: "Container".
func kindLabel(kind inventory.Kind) string {
	if kind == kube.KindPod {
		return "Pod"
	}
	return "Container"
}

// pullFact words a pull class for the report: "Pull fails: the image
// or tag is not in the registry".
func pullFact(e incident.Fact) incident.SectionFact {
	value := pullMeanings[e.Text]
	if value == "" {
		value = e.Text
	}
	return incident.SectionFact{Label: "Pull fails", Value: value}
}
