package scenarios

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
)

var (
	noProbeRe    = regexp.MustCompile(`(?i)\bno readiness probe\b`)
	probeFailsRe = regexp.MustCompile(
		`(?i)readiness (check|probe)( \([^)]*\))? ` +
			`(fails|failed|answers|is failing)`)
	unclearRe = regexp.MustCompile(
		`[Tt]he cause is not clear|[Cc]ause not found|` +
			`[Nn]o cause found|nothing outside it points to one`)
	// notCauseRe is wording that says no cause is known; it must not
	// count as a stated cause.
	notCauseRe = regexp.MustCompile(unclearRe.String() +
		`|the cause is outside the cluster's view`)
	causeClaimRe = regexp.MustCompile(
		`\bbecause\b|[Cc]aused by|\bdue to\b|[Tt]he cause is\b`)
	healthyAgainRe = regexp.MustCompile(
		`(?i)\b(is|are) healthy again|\bhas recovered|\bhave recovered`)
	looksHealthyRe = regexp.MustCompile(
		`(?i)\b(looks|appears|seems) healthy`)
	// hedgedHealthyRe is the cause given with the concession that it
	// looks healthy ("node n3 is what the failing workloads have in
	// common, though it looks healthy"): it says the doubt, so it is not
	// a contradiction.
	hedgedHealthyRe = regexp.MustCompile(
		`(?i)\b(though|although|but|yet)\b[^.]*\b(looks|appears|seems) ` +
			`healthy`)
	loudWordRe = regexp.MustCompile(
		`(^|[^\w-])(critical|outage|emergency)($|[^\w-])`)
	quietWordRe = regexp.MustCompile(
		`(?i)low-priority|not urgent|informational`)
)

// checkContradictions is I1: claims that cannot both be true of one
// incident must not meet in one message.
func checkContradictions(m invMsg) []invViolation {
	own := m.own()
	var out []invViolation
	if noProbeRe.MatchString(own) && probeFailsRe.MatchString(own) {
		out = append(out, invViolation{"I1.readiness-absent-and-failing",
			"says there is no readiness probe and that its check fails"})
	}
	if m.hasIncident() && unclearRe.MatchString(own) &&
		invStatesCause(m, own) {
		out = append(out, invViolation{"I1.cause-stated-and-unclear",
			"states a cause and says the cause is not clear"})
	}
	out = append(out, causeLooksHealthy(own)...)
	return append(out, recoveredWhileFailing(m)...)
}

// statesCause is true when the message tells a cause: the composer
// marked a confidence, or the words name one.
func invStatesCause(m invMsg, own string) bool {
	return m.Msg.Confidence != "" || causeClaimRe.MatchString(
		notCauseRe.ReplaceAllString(own, " "))
}

// causeLooksHealthy catches a cause given with "because" in the same
// sentence that says the cause looks healthy, unless the sentence
// concedes it (hedgedHealthyRe).
func causeLooksHealthy(own string) []invViolation {
	var out []invViolation
	for _, s := range sentences(own) {
		if strings.Contains(s, "because") && looksHealthyRe.MatchString(s) &&
			!hedgedHealthyRe.MatchString(s) {
			out = append(out, invViolation{"I1.cause-given-but-healthy",
				"gives a cause that it says looks healthy: " + s})
		}
	}
	return out
}

// recoveredWhileFailing catches "healthy again" about something the
// still-open incident holds as failing. A resolve may say it: the
// incident is closing.
func recoveredWhileFailing(m invMsg) []invViolation {
	in := m.Dec.Incident
	if !m.hasIncident() || m.Dec.Action == incident.Resolve ||
		in.State == incident.Resolved {
		return nil
	}
	var out []invViolation
	for _, s := range sentences(m.own()) {
		if !healthyAgainRe.MatchString(s) {
			continue
		}
		for _, name := range failingNames(in) {
			if mentions(s, name) {
				out = append(out, invViolation{
					"I1.recovered-but-open",
					name + " is called healthy again while failing: " + s})
			}
		}
	}
	return out
}

// markerForTier is the status marker each incident tier carries.
var markerForTier = map[incident.Tier]string{
	incident.Page:   notification.MarkerPage,
	incident.Notify: notification.MarkerNotify,
	incident.Digest: notification.MarkerLow,
}

// severityForMarker is the route severity each marker goes with.
var severityForMarker = map[string]string{
	notification.MarkerPage:   "critical",
	notification.MarkerNotify: "warning",
	notification.MarkerLow:    "info",
}

// checkSeverity is I1's severity rule: marker, route severity, status,
// tier and loud or quiet words must all say the same level.
func checkSeverity(m invMsg) []invViolation {
	var out []invViolation
	msg := m.Msg
	if msg.Status == notification.StatusResolved {
		if !resolvedMarkerOK(m) {
			out = append(out, invViolation{"I1.severity-resolved-marker",
				"resolved message carries marker " + msg.Marker})
		}
	} else if want, ok := severityForMarker[msg.Marker]; ok &&
		msg.Route.Severity != want {
		out = append(out, invViolation{"I1.severity-marker-route",
			"marker " + msg.Marker + " but route severity " +
				msg.Route.Severity})
	}
	out = append(out, tierMarker(m)...)
	return append(out, severityWords(m)...)
}

// resolvedMarkerOK: a resolved message closes with a resolved or stopped
// marker. One that says the failures moved to another incident closes
// nothing as recovered, so it keeps the marker of its tier.
func resolvedMarkerOK(m invMsg) bool {
	marker := m.Msg.Marker
	if marker == notification.MarkerResolved ||
		marker == notification.MarkerStopped {
		return true
	}
	return m.hasIncident() && m.Dec.Incident.SupersededBy != "" &&
		marker == markerForTier[m.Dec.Incident.Tier]
}

func tierMarker(m invMsg) []invViolation {
	in := m.Dec.Incident
	want, ok := markerForTier[in.Tier]
	if !m.hasIncident() || !ok || m.Dec.Action == incident.Resolve ||
		in.State == incident.Flapping || m.Msg.Marker == want {
		return nil
	}
	return []invViolation{{"I1.severity-tier-marker",
		"tier " + strconv.Itoa(int(in.Tier)) + " but marker " + m.Msg.Marker}}
}

func severityWords(m invMsg) []invViolation {
	own := m.own()
	switch m.Msg.Marker {
	case notification.MarkerPage:
		if quietWordRe.MatchString(own) {
			return []invViolation{{"I1.severity-word-quiet-on-page",
				"page message with a quiet word: " +
					quietWordRe.FindString(own)}}
		}
	case notification.MarkerNotify, notification.MarkerLow:
		if loudWordRe.MatchString(own) {
			return []invViolation{{"I1.severity-word-loud-below-page",
				"below-page message with a loud word: " +
					strings.TrimSpace(loudWordRe.FindString(own))}}
		}
	}
	return nil
}

// kindWords map the words "its node and registry are healthy" uses to
// the kinds of objects they stand for (compose checkedWords).
var kindWords = map[string][]inventory.Kind{
	"node":            {kube.KindNode},
	"image":           {kube.KindImage},
	"registry":        {kube.KindRegistry},
	"configuration":   {kube.KindConfigMap, kube.KindSecret},
	"volumes":         {kube.KindPVC, kube.KindPV},
	"service account": {kube.KindAccount},
	"services":        {kube.KindService},
	"dependencies":    {kube.KindExternalEndpoint},
}

var (
	fineRe = regexp.MustCompile(
		`(?i)\b(healthy|fine|ok)\b( and unchanged)?`)
	namedFineRe = `( (and|or) [\w-]+|, [\w-]+)* ` +
		`(is|are|looks|runs|run) (\w+ ){0,2}(healthy|fine|ok)\b`
	checkedLineRe = regexp.MustCompile(
		`(?i)\b(its|their) ([^.;]*?) (is|are) healthy and unchanged`)
)

// checkFailingNotFine is I3: an entity the incident holds as failing
// must not be called fine, by name or as a kind "checked and fine".
func checkFailingNotFine(m invMsg) []invViolation {
	if !m.hasIncident() {
		return nil
	}
	in := m.Dec.Incident
	var out []invViolation
	for _, s := range sentences(m.own()) {
		if healthyAgainRe.MatchString(s) || !fineRe.MatchString(s) {
			continue
		}
		out = append(out, namedFine(in, s)...)
		out = append(out, kindFine(in, s)...)
	}
	return out
}

func namedFine(in incident.Incident, s string) []invViolation {
	var out []invViolation
	for _, name := range failingNames(in) {
		re := regexp.MustCompile(
			`(^|[^\w/.-])` + regexpQuote(name) + namedFineRe)
		if re.MatchString(s) {
			out = append(out, invViolation{"I3.named-failing-called-fine",
				name + " is failing but called fine: " + s})
		}
	}
	return out
}

func kindFine(in incident.Incident, s string) []invViolation {
	line := checkedLineRe.FindStringSubmatch(s)
	if line == nil {
		return nil
	}
	var out []invViolation
	for word, kinds := range kindWords {
		if !mentionsWord(line[2], word) {
			continue
		}
		if f := failingOfKind(in, kinds); f != "" {
			out = append(out, invViolation{"I3.checked-kind-failing",
				word + " checked fine but " + f + " is failing: " + s})
		}
	}
	return out
}

func failingOfKind(in incident.Incident, kinds []inventory.Kind) string {
	for _, f := range in.Members {
		if f.Advisory || f.Health < detection.Degraded ||
			f.Health > detection.Failing {
			continue
		}
		for _, k := range kinds {
			if f.Entity.Kind == k {
				return string(k) + " " + f.Entity.Name
			}
		}
	}
	return ""
}
