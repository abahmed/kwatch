package explain

import (
	"regexp"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/failtext"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/logclass"
)

// A crashing workload whose own last words state, with no room for
// another reading, that its own setup is wrong (an unknown flag, an
// unset environment variable, a port already in use, a schema the code
// does not match) is its own cause. Only the classes below are read,
// and each needs two independent signs: the log classifier names the
// class and the line holds the class's own words. A class an upstream
// object may produce (a refused connection, a timeout, a name that does
// not resolve, a certificate, a rejected login, a forbidden request, a
// full disk) is never read here: the dependency rows own them. Words
// alone are never proof: the row is capped below high confidence, so
// the cause is told as likely, and an upstream cause that scores
// higher still wins.

// OwnLogRow is the row that blames the workload for what its log says.
const OwnLogRow = "log-names-own-setup"

// OwnLogMaxConfidence caps a cause read from log text alone: it is
// likely, never certain.
const OwnLogMaxConfidence = ConfidenceHigh - 0.01

var ownLogRows = []Row{{
	Name: OwnLogRow,
	Cause: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: ownSetupModes},
	Link: LinkSelf,
	// A pod between crashes fails its probes or is not ready; the
	// crash is required of the text, not of the mode.
	Effect: podSide(callerFailuresAnd(detection.ModeProbe,
		detection.ModeNotReady, detection.ModeCreateError,
		detection.ModeImagePull, modeRunContainerError)...),
	Prior: 0.6, Inside: true,
}}

// upstreamWords are words of a line that an object outside the workload
// may have caused: the line is then not the program's own words.
var upstreamWords = regexp.MustCompile(
	failtext.Unmet + `|connection closed|timed? ?out|\bdial\b|\btls\b|` +
		`x509|certificate|unauthori[sz]ed|` +
		`forbidden|authentication failed|password|credential|` +
		`permission denied|unreachable|\beof\b|` +
		`\b(401|403|429|500|502|503|504)\b|no space left`)

// remoteAddress matches an address or URL in a line: a service the
// program talked to, whose answer may be what the line is about.
var remoteAddress = regexp.MustCompile(
	`://|[a-z][a-z0-9-]*(\.[a-z0-9-]+)*:\d{2,5}\b`)

// OwnLogMode reads the class of a line, when its words leave no other
// reading, and reports its mode.
func OwnLogMode(line string) (detection.Mode, bool) {
	class, ok := readOwnLog(line)
	return class.mode, ok
}

// readOwnLog is the class of a line whose words leave no other reading.
func readOwnLog(line string) (ownLogClass, bool) {
	text := strings.ToLower(line[:min(len(line), dependencyScanMax)])
	if c, ok := kubeletClassOf(text); ok {
		return c, true
	}
	if text == "" || quietLine(line) {
		return ownLogClass{}, false
	}
	if c, ok := sentenceClassOf(line, text); ok {
		return c, true
	}
	if upstreamWords.MatchString(text) {
		return ownLogClass{}, false
	}
	if _, dependency := DependencyIn(line); dependency {
		return ownLogClass{}, false
	}
	return ownLogClassOf(line, text)
}

// quietLine reports a line the program wrote at a level below error: a
// warning ("SENTRY_DSN not set; error reporting disabled") is how it
// goes on without a setting, not why it stopped.
func quietLine(line string) bool {
	switch logclass.Level(line) {
	case "warn", "info", "debug":
		return true
	}
	return false
}

// ownLogModes are the pseudo modes of effect's workload when the error
// text of its failing unit holds one of the classes. A unit whose lines
// name different classes says nothing: the text must name one reading.
// Lines of no class are ignored.
func (v *view) ownLogModes(effect inventory.EntityID) []detection.Mode {
	if v.s.NoLogLines {
		return nil
	}
	unit, ok := v.unitOf(effect)
	if !ok {
		return nil
	}
	class, ok := v.ownLogOf(unit)
	switch {
	case !ok,
		class.startup && v.ranLong(unit),
		!class.ordinal && !v.siblingsAllFail(unit),
		!class.present && v.changeWindowIncomplete(unit),
		class.mode == ModeOwnBinary && v.archNamed(unit),
		// The version before ran the command its image has: the release
		// is what changed, and says more.
		class.mode == ModeOwnMissingCommand && v.onNewRevision(unit),
		(class.mode == ModeOwnInvalidSetting ||
			class.mode == ModeOwnCode ||
			class.mode == ModeOwnMissingConfig) && v.configHidden(),
		class.mode == ModeOwnMissingConfig && v.secretMakerHidden():
		return nil
	}
	return []detection.Mode{class.mode}
}

// ranLong reports a unit with a container whose last run ended in an
// error after startRun or more. A setup that is wrong stops a program
// at its start: a run that served for an hour stopped for something
// else, whatever line its log held first.
func (v *view) ranLong(unit inventory.EntityID) bool {
	for _, id := range v.s.Model.Related(unit, inventory.PartOf,
		inventory.Incoming) {
		e, ok := v.s.Model.Entity(id)
		if ok && restartedAfterError(v.s.Model, id) &&
			!stoppedAtStart(e) {
			return true
		}
	}
	return false
}

// archNamed reports a unit whose failure already names its node's CPU:
// the image or the choice of node may be wrong, and the line does not
// say which. The finding states the mismatch, so no side is blamed.
func (v *view) archNamed(unit inventory.EntityID) bool {
	for _, f := range v.unitFindingsIn(unit, ownSetupFailures) {
		for _, e := range f.Evidence {
			if e.Label == detection.EvidenceArchNode {
				return true
			}
		}
	}
	return false
}

// configHidden reports that kwatch cannot read Secrets or ConfigMaps
// (a trimmed RBAC): the line "invalid configuration", or one that a Secret
// is not found, may be the doing of an object it cannot see, so the line
// alone is not read as the cause.
func (v *view) configHidden() bool {
	return !v.s.verifiable(kube.KindConfigMap) ||
		!v.s.verifiable(kube.KindSecret)
}

// secretMakerHidden reports that kwatch cannot read a tool's kind that
// makes Secrets: what is missing may be its doing.
func (v *view) secretMakerHidden() bool {
	return slices.ContainsFunc(secretMakerKinds,
		func(kind inventory.Kind) bool { return !v.s.verifiable(kind) })
}

// ownLogOf is the class of the failing unit's own error text. Every line
// of the unit that holds any class must agree.
func (v *view) ownLogOf(unit inventory.EntityID) (ownLogClass, bool) {
	var found ownLogClass
	for _, f := range v.unitFindingsIn(unit, ownSetupFailures) {
		for _, text := range v.callTexts(f) {
			class, ok := readOwnLog(text)
			switch {
			case !ok:
				continue
			case found.mode != "" && class.mode != found.mode:
				return ownLogClass{}, false
			}
			found = class
		}
	}
	return found, found.mode != ""
}

// ownLogLine is the text an own-log cause was read from, for the
// message to quote: the first own error line of the root's failing pods
// that holds the cause's class.
func (s Snapshot) ownLogLine(c Cause) string {
	if c.Row != OwnLogRow {
		return ""
	}
	for _, id := range sortedFindingIDs(s) {
		if !ownedBy(s, id, c.Root) {
			continue
		}
		for _, text := range s.ownTexts(id) {
			if mode, ok := OwnLogMode(text); ok && mode == c.Mode {
				return text
			}
		}
	}
	return ""
}

// ownLogOnly reports a candidate blamed only through the own-log row:
// what it stands on is text. A line that is proof by itself
// (ownLogClass.proof) is not capped.
func ownLogOnly(c *candidate) bool {
	found := false
	for _, how := range c.covers {
		if how.derived || how.match.row.Name == selfRow.Name {
			continue
		}
		if how.match.row.Name != OwnLogRow ||
			proofMode(how.match.causeMode) {
			return false
		}
		found = true
	}
	return found
}

// siblingsAllFail reports a unit whose siblings, the other pods of its
// own controller, all fail too: a setup that is wrong fails every
// replica of the same template. When some replicas are healthy, what
// differs between them (a node, a zone) is the cause to look at, and
// the line only says how the unlucky ones fail.
func (v *view) siblingsAllFail(unit inventory.EntityID) bool {
	for _, owner := range v.s.Model.Related(unit, inventory.OwnedBy,
		inventory.Outgoing) {
		for _, pod := range v.s.Model.Related(owner, inventory.OwnedBy,
			inventory.Incoming) {
			if pod.Kind == unit.Kind && !v.unitFailing(pod) {
				return false
			}
		}
	}
	return true
}
