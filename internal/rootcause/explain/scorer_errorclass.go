package explain

import (
	"regexp"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/failtext"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

func init() {
	scorers = append(scorers, scorer{"error-class", scoreErrorClass})
}

// errorClass is a family of failure messages and the kinds of object
// that can produce it. The table is data: a class says what its words
// fit, never which workload failed.
type errorClass struct {
	name string
	// kind names the error for a reader, as "rejected credentials";
	// empty for a class whose text already says what it is (a refused
	// connection, a panic).
	kind string
	// markers are lower-case words of the messages in the class.
	markers []string
	// words, when set, match more of the class's messages: the wording
	// of failed calls that package failtext knows.
	words *regexp.Regexp
	// fits are the candidate kinds the class points at.
	fits []inventory.Kind
	// misfits are the kinds the class argues against.
	misfits []inventory.Kind
	// addressKeys lets a misfit kind off when a changed key names an
	// address: a changed DB_HOST can explain a timeout.
	addressKeys bool
	// newMisfits are kinds the class rules out while their only
	// change is their creation: a first rollout has no previous
	// template to blame for a refused connection.
	newMisfits []inventory.Kind
	// vetoes are kinds the class rules out: the words are the
	// cluster's own answer, so what the failures share is no cause.
	vetoes []inventory.Kind
	// peerKinds are kinds the class rules out while the failed calls
	// name an endpoint kwatch's own probe finds failing: the words are
	// the peer's certificate, not one this workload mounts.
	peerKinds []inventory.Kind
}

var (
	configKinds = []inventory.Kind{kube.KindConfigMap, kube.KindSecret}
	// codeKinds are the workloads a new image or template changes.
	codeKinds = []inventory.Kind{kube.KindDeployment,
		kube.KindStatefulSet, kube.KindDaemonSet}
	// networkKinds are the objects that decide whether a call arrives.
	networkKinds = []inventory.Kind{kube.KindNetworkPolicy,
		kube.KindService, kube.KindNode, kube.KindExternalEndpoint}
)

// errorClasses are tried in order: the first class that names half of
// the failures decides.
var errorClasses = []errorClass{
	invalidSettingClass,
	programDefect,
	{name: "an API server that fails its own request",
		markers: []string{"internal error occurred: failed to decrypt",
			"internal error occurred: authorization webhook"},
		vetoes: []inventory.Kind{KindFailureSignature},
		misfits: []inventory.Kind{kube.KindNode,
			kube.KindZone, kube.KindNodePool, kube.KindDeployment,
			kube.KindSecret, kube.KindConfigMap}},
	expiredCertificateClass,
	{name: "a certificate the node does not trust",
		markers: []string{"signed by unknown authority",
			"failed to verify certificate"},
		fits: []inventory.Kind{kube.KindRegistry}, misfits: codeKinds},
	rejectedCertificateClass,
	rejectedCredentialsClass,
	missingSchemaClass,
	fullDiskClass,
	forbiddenClass,
	connectionClass,
}

var invalidSettingClass = errorClass{
	name: "a configuration value the program cannot read",
	kind: "an invalid setting",
	markers: slices.Concat([]string{"parsing ", "invalid syntax",
		"unmarshal", "strconv.", "invalid character",
		"failed to parse", "cannot parse", "yaml:"},
		configDictionary),
	fits: configKinds}

var connectionClass = errorClass{
	name:    "a connection that does not arrive",
	markers: append([]string{"dial tcp"}, connectionDictionary...),
	words:   unreached,
	fits:    networkKinds, misfits: configKinds, addressKeys: true,
	newMisfits: codeKinds}

var (
	// unreached is a connection to another address that does not arrive
	// or is refused. Something that merely took too long is not one, and
	// a plain "cannot connect" does not say how: a wrong setting may be
	// behind it.
	unreached = regexp.MustCompile(failtext.Refused + `|` +
		failtext.ConnectTimeout + `|` + failtext.NoRoute)
	// dependencyError is any call to another address that fails: the
	// error is about what the program calls, not the program.
	dependencyError = regexp.MustCompile(failtext.Unmet +
		`|dial (?:tcp|udp)|tls handshake`)
)

// describes reports text in the words of the class.
func (c errorClass) describes(text string) bool {
	return hasMarker(text, c.markers) ||
		c.words != nil && c.words.MatchString(strings.ToLower(text))
}

// aboutDependency reports an error about what the program calls.
func aboutDependency(text string) bool {
	return dependencyError.MatchString(strings.ToLower(text))
}

// programDefect is a crash in the program's own code. A setting, a
// policy, a permission or a node does not write these words; a misfit
// only lowers the score, since an edit may still trigger a defect.
var programDefect = errorClass{
	name: "a defect in the program's own code",
	markers: []string{"nil pointer dereference", "index out of range",
		"slice bounds out of range", "runtime error",
		"segmentation fault"},
	fits: codeKinds,
	misfits: slices.Concat(configKinds, rbacKinds,
		[]inventory.Kind{kube.KindNetworkPolicy, kube.KindNode}),
}

// quotesProgramDefect reports error text that is a defect of the
// program's own code.
func quotesProgramDefect(text string) bool {
	return hasMarker(text, programDefect.markers)
}

// addressKeyMarkers mark a config key that holds where to connect.
var addressKeyMarkers = []string{"host", "url", "uri", "addr", "port",
	"dsn", "endpoint", "server"}

// scoreErrorClass reads what the failures' errors say they are and asks
// whether the candidate is the kind of object that causes that.
func scoreErrorClass(v *view, c *candidate) outcome {
	if dnsConfigCause(c) || ownSettingCause(c) {
		return outcome{}
	}
	// A workload blamed for itself is read only when it is new: its
	// creation is no cause (ownCreation), and errors its first version
	// cannot explain veto it as they veto its rollout.
	self := c.isSelf()
	effects := c.others()
	if len(effects) == 0 || self && !v.onlyCreated(c.id) {
		return outcome{}
	}
	for _, class := range errorClasses {
		if v.describedBy(class, effects)*2 < len(effects) {
			continue
		}
		out := v.classOutcome(class, c)
		if self && out.veto == "" {
			return outcome{}
		}
		return out
	}
	// No marker names a class: the last error line is read instead.
	return v.readLogLine(effects, c, self)
}

// describedBy counts the effects whose error text class describes.
func (v *view) describedBy(
	class errorClass, effects []inventory.EntityID,
) int {
	named := 0
	for _, effect := range effects {
		if class.describes(v.errorText(effect)) {
			named++
		}
	}
	return named
}

// readLogLine is the outcome of the class the log reader names for the
// effects' error lines, marked capped so it is told as likely.
func (v *view) readLogLine(
	effects []inventory.EntityID, c *candidate, self bool,
) outcome {
	class, ok := v.logLineClass(effects)
	if !ok {
		return outcome{}
	}
	out := v.classOutcome(class, c)
	if out.weight < 0 || out.veto != "" {
		// A line read without a marker may lift a cause, never lower
		// or rule one out: reading it never changes which root is named.
		return outcome{}
	}
	out.capped = true
	if self {
		return outcome{}
	}
	return out
}

func (v *view) classOutcome(class errorClass, c *candidate) outcome {
	switch {
	case slices.Contains(class.peerKinds, c.id.Kind) && v.callsFailingPeer(c):
		return outcome{code: rootcause.ProofErrorMisfits,
			veto: "the errors describe " + class.name + " of the " +
				"endpoint the calls name, which fails its own probe"}
	case slices.Contains(class.vetoes, c.id.Kind):
		return outcome{code: rootcause.ProofErrorMisfits,
			veto: "the errors describe " + class.name +
				", which only the API server can explain"}
	case slices.Contains(class.fits, c.id.Kind):
		return outcome{weight: ErrorClassWeight,
			code: rootcause.ProofErrorFits,
			text: "the errors describe " + class.name +
				", which fits a " + string(c.id.Kind)}
	case slices.Contains(class.misfits, c.id.Kind) &&
		!(class.addressKeys && v.changesAddress(c.id)):
		return outcome{weight: -ErrorClassPenalty,
			code: rootcause.ProofErrorMisfits,
			text: "the errors describe " + class.name +
				", which a " + string(c.id.Kind) + " does not cause"}
	case slices.Contains(class.newMisfits, c.id.Kind) &&
		v.onlyCreated(c.id):
		return outcome{code: rootcause.ProofErrorMisfits,
			veto: "the errors describe " + class.name +
				", which the first rollout of a new " +
				string(c.id.Kind) + " does not cause"}
	}
	return outcome{}
}

// onlyCreated reports an object whose last change in the window is its
// creation, with nothing but the deletion of an earlier object of the
// same name before it: it has no earlier version to differ from.
func (v *view) onlyCreated(id inventory.EntityID) bool {
	changes := v.changesOf(id)
	if len(changes) == 0 || !changes[len(changes)-1].Created {
		return false
	}
	for _, change := range changes {
		if !change.Created && !change.Deleted {
			return false
		}
	}
	return true
}

// changesAddress reports a changed key that holds an address.
func (v *view) changesAddress(id inventory.EntityID) bool {
	for _, key := range v.changedKeys(id) {
		if hasMarker(key, addressKeyMarkers) {
			return true
		}
	}
	return false
}

// ErrorKind names the kind of error a failure's text is, in the words
// a reader needs ("rejected credentials"), or reports false for text no
// class names. The first class with a marker in the text decides.
func ErrorKind(text string) (string, bool) {
	for _, class := range errorClasses {
		if class.describes(text) {
			return class.kind, class.kind != ""
		}
	}
	return "", false
}

// LikelyCause is the class text of a line no marker names but the log
// reader does ("credentials the server rejects"), which a message
// words as a likely cause. It is false when a marker names the line.
func LikelyCause(line string) (string, bool) {
	for _, class := range errorClasses {
		if class.describes(line) {
			return "", false
		}
	}
	class, ok := classOfLine(line)
	return class.name, ok
}

func hasMarker(text string, markers []string) bool {
	text = strings.ToLower(text)
	for _, marker := range markers {
		if containsInOrder(text, marker) {
			return true
		}
	}
	return false
}

// containsInOrder reports whether text holds marker; a "*" in marker
// stands for any text on the same line, so `relation "*" does not
// exist` needs both parts in that order.
func containsInOrder(text, marker string) bool {
	head, tail, wild := strings.Cut(marker, "*")
	if !wild {
		return strings.Contains(text, marker)
	}
	for at := 0; ; {
		i := strings.Index(text[at:], head)
		if i < 0 {
			return false
		}
		rest := text[at+i+len(head):]
		if end := strings.IndexByte(rest, '\n'); end >= 0 {
			rest = rest[:end]
		}
		if containsInOrder(rest, tail) {
			return true
		}
		at += i + 1
	}
}
