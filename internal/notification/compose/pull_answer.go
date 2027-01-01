package compose

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// maxAnswer bounds the registry's answer a pull sentence quotes.
const maxAnswer = 80

// pullError matches the text of a failed pull among a finding's evidence.
var pullError = regexp.MustCompile(`(?i)failed to (pull|resolve|authorize)|` +
	`pull access denied|manifest unknown|\bnot found\b|\bunauthorized\b|` +
	`\bforbidden\b|toomanyrequests`)

// missingImageSaid is the pull error of a container whose registry has
// no such image or tag: the kubelet's Failed event, else its back-off
// note, which current kubelets end with the pull's error. "" for any
// other answer, which its own sentences word.
func missingImageSaid(m detection.Finding) string {
	for _, label := range []string{detection.EvidencePullError,
		"message"} {
		if said := evidence(m, label); rootcause.MissingImage(said) != "" {
			return said
		}
	}
	return ""
}

// missingImageText is "Image docker.io/library/web:1.27-alpne does not
// exist: docker.io answers "not found"." The image is the one the error
// names, since a pod can pull several.
func missingImageText(said string) string {
	image := rootcause.MissingImage(said)
	return "Image " + image + " does not exist: " +
		rootcause.RegistryHost(image) + " answers " + quoted("not found") +
		"."
}

// pullSentence says that the image cannot be pulled, from which
// registry host, and what the registry answered: `Its image cannot be
// pulled: ghcr.io answers "403 Forbidden".` The answer is the end of the
// error, where an OCI client puts it: the start is the image and the
// URL, which the host already names.
func pullSentence(f caseFacts) string {
	host, answer := "", ""
	for _, m := range failing(f.members) {
		if image := evidence(m, "image"); image != "" && host == "" {
			host = rootcause.RegistryHost(image)
		}
		for _, label := range []string{detection.EvidencePullError, "message",
			detection.EvidenceError} {
			if text := evidence(m, label); answer == "" &&
				pullError.MatchString(text) {
				answer = registryAnswer(text)
			}
		}
	}
	what := "Its image"
	if image := evidence(f.lead, "image"); image != "" &&
		previousSaidByLead(f) {
		// The lead says the release by its short name only.
		what = "Image " + image
	}
	switch {
	case host != "" && answer != "":
		return what + " cannot be pulled: " + host + " answers " +
			quoted(answer) + "."
	case host != "":
		return what + " cannot be pulled from " + host + "."
	}
	return what + " cannot be pulled."
}

// unsaidAnswer is the registry's answer inside a back-off note, for a
// lead that already says the pull fails and an incident with neither a
// cause nor an investigated pull error to say why.
func unsaidAnswer(f caseFacts, said string) []sentence {
	if f.p.Cause != nil || investigated(f, incident.FactPull) != "" ||
		!pullError.MatchString(said) {
		return nil
	}
	who := "The registry"
	if image := evidence(f.lead, "image"); image != "" {
		who = rootcause.RegistryHost(image)
	}
	return []sentence{{part: partProof, weight: weightError,
		text: who + " answers " + quoted(registryAnswer(said)) + "."}}
}

// registryAnswer is the end of a pull error, after its last ": ", kept
// whole up to maxAnswer runes and cut from the front beyond that.
func registryAnswer(text string) string {
	text = strings.TrimSpace(text)
	if i := strings.LastIndex(text, ": "); i >= 0 {
		text = text[i+2:]
	}
	runes := []rune(strings.TrimRight(text, " ."))
	if len(runes) > maxAnswer {
		runes = runes[len(runes)-maxAnswer:]
		return "…" + strings.TrimLeft(string(runes), " ,;:")
	}
	return string(runes)
}
