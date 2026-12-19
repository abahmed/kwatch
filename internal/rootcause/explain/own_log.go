package explain

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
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

// Pseudo modes of a workload whose own log says its setup is wrong. The
// finer mode names the class.
const (
	ModeOwnInvalidSetting detection.Mode = "Own.Setup.InvalidSetting"
	ModeOwnPortInUse      detection.Mode = "Own.Setup.PortInUse"
	ModeOwnSchema         detection.Mode = "Own.Setup.Schema"
)

// OwnLogMaxConfidence caps a cause read from log text alone: it is
// likely, never certain.
const OwnLogMaxConfidence = ConfidenceHigh - 0.01

var ownLogRows = []Row{{
	Name: OwnLogRow,
	Cause: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: []detection.Mode{ModeOwnInvalidSetting, ModeOwnPortInUse,
			ModeOwnSchema}},
	Link: LinkSelf,
	// A pod between crashes fails its probes or is not ready; the
	// crash is required of the text, not of the mode.
	Effect: podSide(callerFailuresAnd(detection.ModeProbe,
		detection.ModeNotReady)...),
	Prior: 0.6, Inside: true,
}}

// ownLogClass is one class of line the row reads.
type ownLogClass struct {
	mode  detection.Mode
	class logclass.Class
	words *regexp.Regexp
	// local marks a class whose line names an address of the process
	// itself (the port it cannot bind); for any other class an address
	// in the line is a service the program talked to.
	local bool
}

// ownLogClasses are the only classes read. Each regexp holds the words
// that leave no other reading of the line.
var ownLogClasses = []ownLogClass{
	{ModeOwnInvalidSetting, logclass.InvalidSetting, regexp.MustCompile(
		`unknown (flag|option|argument|setting|level|key)|` +
			`flag provided but not defined|` +
			`unrecognized (flag|option|argument)|` +
			`invalid (configuration|config|value for|flag|option|` +
			`setting)|\b(is|are) required\b|` +
			`(environment variable|env var|config key|setting)\b.*` +
			`\b(not set|unset|missing)\b|` +
			`\bmissing (required )?(flag|argument|option|key)\b|` +
			`\bconfig(uration)? (key )?(is )?missing\b|` +
			`cannot parse|failed to parse|failed to load config`), false},
	{ModeOwnPortInUse, logclass.PortInUse, regexp.MustCompile(
		`address already in use|eaddrinuse|port .* already in use|` +
			`port is already allocated`), true},
	{ModeOwnSchema, logclass.MissingSchema, regexp.MustCompile(
		`migrat(e|ion|ions)\b.*\b(failed|error|dirty)\b|` +
			`failed to (run|apply|execute) migrat|dirty database|` +
			`relation ".*" does not exist|` +
			`(table|column) .*(does not|doesn't) exist|` +
			`schema version \d+ is (newer|older) than`), false},
}

// upstreamWords are words of a line that an object outside the workload
// may have caused: the line is then not the program's own words.
var upstreamWords = regexp.MustCompile(
	`connection (refused|reset|timed out|closed)|timed? ?out|` +
		`no such host|\bdial\b|\btls\b|x509|certificate|unauthori[sz]ed|` +
		`forbidden|authentication failed|password|credential|` +
		`permission denied|deadline exceeded|unreachable|\beof\b|` +
		`\b(401|403|429|500|502|503|504)\b|no space left`)

// remoteAddress matches an address or URL in a line: a service the
// program talked to, whose answer may be what the line is about.
var remoteAddress = regexp.MustCompile(
	`://|[a-z][a-z0-9-]*(\.[a-z0-9-]+)*:\d{2,5}\b`)

// OwnLogMode reads the class of a line, when its words leave no other
// reading, and reports its mode.
func OwnLogMode(line string) (detection.Mode, bool) {
	text := strings.ToLower(line[:min(len(line), dependencyScanMax)])
	if text == "" || upstreamWords.MatchString(text) {
		return "", false
	}
	if _, dependency := DependencyIn(line); dependency {
		return "", false
	}
	class, _, ok := logclass.Classify(line)
	if !ok {
		return "", false
	}
	for _, c := range ownLogClasses {
		if c.class == class && c.words.MatchString(text) &&
			(c.local || !remoteAddress.MatchString(text)) {
			return c.mode, true
		}
	}
	return "", false
}

// ownLogModes are the pseudo modes of effect's workload when the error
// text of its crashing unit holds one of the classes. Units that say
// different things, and units whose lines are not all of the class,
// say nothing: the text must name one reading.
func (v *view) ownLogModes(effect inventory.EntityID) []detection.Mode {
	if v.s.NoLogLines {
		return nil
	}
	unit, ok := v.unitOf(effect)
	if !ok || !v.siblingsAllFail(unit) || v.changeWindowIncomplete(unit) {
		return nil
	}
	mode, _, ok := v.ownLogOf(unit)
	if !ok || (mode == ModeOwnInvalidSetting && v.configHidden()) {
		return nil
	}
	return []detection.Mode{mode}
}

// configHidden reports that kwatch cannot read Secrets or ConfigMaps
// (a trimmed RBAC): the line "invalid configuration" may be the doing
// of an object it cannot see, so the line alone is not read as the
// cause.
func (v *view) configHidden() bool {
	return !v.s.verifiable(kube.KindConfigMap) ||
		!v.s.verifiable(kube.KindSecret)
}

// ownLogOf is the class and the line of the crashing unit's own error
// text. Every line of the unit that holds any class must agree.
func (v *view) ownLogOf(
	unit inventory.EntityID,
) (detection.Mode, string, bool) {
	var mode detection.Mode
	line := ""
	for _, f := range v.unitFindings(unit) {
		for _, text := range v.callTexts(f) {
			m, ok := OwnLogMode(text)
			switch {
			case !ok:
				continue
			case mode != "" && m != mode:
				return "", "", false
			}
			mode, line = m, text
		}
	}
	return mode, line, mode != ""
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
// what it stands on is text.
func ownLogOnly(c *candidate) bool {
	found := false
	for _, how := range c.covers {
		if how.derived || how.match.row.Name == selfRow.Name {
			continue
		}
		if how.match.row.Name != OwnLogRow {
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
