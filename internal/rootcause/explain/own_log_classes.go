package explain

import (
	"regexp"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/logclass"
)

// Pseudo modes of a workload whose own log, or the kubelet's answer to
// its start, says its setup is wrong. The finer mode names the class.
const (
	ModeOwnInvalidSetting detection.Mode = "Own.Setup.InvalidSetting"
	ModeOwnPortInUse      detection.Mode = "Own.Setup.PortInUse"
	ModeOwnSchema         detection.Mode = "Own.Setup.Schema"
	ModeOwnLibrary        detection.Mode = "Own.Setup.MissingLibrary"
	ModeOwnUnservedAPI    detection.Mode = "Own.Setup.UnservedAPI"
	ModeOwnBinary         detection.Mode = "Own.Setup.Binary"
	ModeOwnThreads        detection.Mode = "Own.Setup.Threads"
	ModeOwnDataFiles      detection.Mode = "Own.Setup.DataFiles"
	ModeOwnClusterState   detection.Mode = "Own.Setup.ClusterState"
	ModeOwnRootImage      detection.Mode = "Own.Setup.RootImage"
	ModeOwnMountShare     detection.Mode = "Own.Setup.MountShare"
	ModeOwnMissingConfig  detection.Mode = "Own.Setup.MissingConfig"
	ModeOwnMissingImage   detection.Mode = "Own.Setup.MissingImage"
	ModeOwnMissingCommand detection.Mode = "Own.Setup.MissingCommand"
	ModeOwnCode           detection.Mode = "Own.Setup.Code"
	ModeOwnImagePlatform  detection.Mode = "Own.Setup.ImagePlatform"
	ModeOwnSeccomp        detection.Mode = "Own.Setup.SeccompProfile"
)

// ownSetupModes are every mode of the classes, for the row's cause.
var ownSetupModes = []detection.Mode{ModeOwnInvalidSetting,
	ModeOwnPortInUse, ModeOwnSchema, ModeOwnLibrary, ModeOwnUnservedAPI,
	ModeOwnBinary, ModeOwnThreads, ModeOwnDataFiles, ModeOwnClusterState,
	ModeOwnRootImage, ModeOwnMountShare, ModeOwnMissingConfig,
	ModeOwnMissingImage, ModeOwnMissingCommand, ModeOwnCode,
	ModeOwnImagePlatform, ModeOwnSeccomp}

// ownLogClass is one class of line the row reads.
type ownLogClass struct {
	mode detection.Mode
	// class is the log classifier's own name for the line, a second sign
	// beside words. Empty for a class whose words are one fixed sentence
	// of a runtime, a library or the kubelet: they need no second sign.
	class logclass.Class
	words *regexp.Regexp
	// local marks a class whose line names an address of the process
	// itself (the port it cannot bind) or a line of its source
	// ("main.go:52"); for any other class an address in the line is a
	// service the program talked to.
	local bool
	// ordinal marks a class about data one replica of a StatefulSet
	// keeps for itself: its siblings may be healthy.
	ordinal bool
	// present marks a line that states what is wrong right now, in the
	// kubelet's or the kernel's words. An edit out of sight may have led
	// to it, but the line stays true, so it is read all the same.
	present bool
	// proof marks a line of the kubelet or the kernel that is about the
	// workload's own spec or image alone: no other object can be behind
	// it, so the cause it names is not capped below high confidence.
	proof bool
}

// ownLogClasses are the only classes read. Each regexp holds the words
// that leave no other reading of the line.
var ownLogClasses = []ownLogClass{
	{mode: ModeOwnInvalidSetting, class: logclass.InvalidSetting,
		words: regexp.MustCompile(
			`unknown (flag|option|argument|setting|level|key)|` +
				`flag provided but not defined|` +
				`unrecognized (flag|option|argument)|` +
				`invalid (configuration|config|value for|flag|option|` +
				`setting)|\b(is|are) required\b|` +
				`(environment variable|env var|config key|setting)\b.*` +
				`\b(not set|unset|missing)\b|` +
				`\bmissing (required )?(flag|argument|option|key)\b|` +
				`\bconfig(uration)? (key )?(is )?missing\b|` +
				`cannot parse|failed to parse|failed to load config`)},
	{mode: ModeOwnInvalidSetting, words: regexp.MustCompile(
		`\bconnection string '[^']*' not found|` +
			`\brequires connection string '|` +
			`\bno connection string named '`)},
	{mode: ModeOwnPortInUse, class: logclass.PortInUse,
		words: regexp.MustCompile(
			`address already in use|eaddrinuse|port .* already in use|` +
				`port is already allocated`), local: true},
	{mode: ModeOwnSchema, class: logclass.MissingSchema,
		words: regexp.MustCompile(
			`migrat(e|ion|ions)\b.*\b(failed|error|dirty)\b|` +
				`failed to (run|apply|execute) migrat|dirty database|` +
				`relation ".*" does not exist|` +
				`(table|column) .*(does not|doesn't) exist|` +
				`schema version \d+ is (newer|older) than`)},
	{mode: ModeOwnLibrary, words: regexp.MustCompile(
		`could not load file or assembly '|` +
			`\bcannot find module '|\bno module named '?[a-z_]|` +
			`error while loading shared libraries:|` +
			`could not find or load main class`)},
	{mode: ModeOwnUnservedAPI, words: regexp.MustCompile(
		`failed to (list|watch) \*?v\d+((alpha|beta)\d+)?\.\w+: ` +
			`the server could not find the requested resource`)},
	{mode: ModeOwnBinary, words: regexp.MustCompile(
		`\bexec format error\b`)},
	{mode: ModeOwnThreads, words: regexp.MustCompile(
		`unable to create (new )?native thread|` +
			`\bfork: (retry: )?resource temporarily unavailable|` +
			`pthread_create failed`)},
	{mode: ModeOwnDataFiles, ordinal: true, words: regexp.MustCompile(
		`\bdatabase files are corrupt|database disk image is malformed|` +
			`\bdatabase files are incompatible with server|` +
			`invalid checkpoint record`)},
	{mode: ModeOwnClusterState, ordinal: true, words: regexp.MustCompile(
		`\bcluster id mismatch\b|doesn't match stored clusterid|` +
			`previous cluster state found|` +
			`it may not be safe to bootstrap the cluster`)},
	{mode: ModeOwnRootImage, present: true, proof: true,
		words: regexp.MustCompile(`container has runasnonroot and ` +
			`image (will run as root|has non-numeric user)`)},
	{mode: ModeOwnMountShare, present: true, proof: true,
		words: regexp.MustCompile(`is not a shared( or slave)? mount`)},
	{mode: ModeOwnMissingConfig, present: true, words: regexp.MustCompile(
		`^(configmap|secret) "[^"]+" not found$|` +
			`^couldn't find key \S+ in (configmap|secret) `)},
	{mode: ModeOwnSeccomp, present: true, proof: true,
		words: regexp.MustCompile(`cannot load seccomp profile "[^"]+": ` +
			`open \S+: no such file or directory`)},
	// Before the missing image: containerd ends this answer with "not
	// found" as well, but the image is there, for other CPUs.
	{mode: ModeOwnImagePlatform, present: true, proof: true,
		words: regexp.MustCompile(`no match for platform in manifest|` +
			`no matching manifest for \S+ in the manifest list`)},
	{mode: ModeOwnMissingImage, present: true, words: regexp.MustCompile(
		`code = notfound desc = failed to pull (and unpack )?image|` +
			`failed to pull .*manifest unknown`)},
	{mode: ModeOwnMissingCommand, present: true, words: regexp.MustCompile(
		`\bexec: "[^"]+": (executable file not found in \$path|` +
			`(stat \S+: )?no such file or directory)|` +
			`^(\S*/)?(ba|da|a)?sh: (exec: )?(line )?\d*:? ?\S+: ` +
			`(command )?not found$`)},
	// The language runtime stopped the program at an operation no input
	// makes legal. What led there may be new data or a new setting, so a
	// change that fits better still wins; the crash itself is in the code.
	{mode: ModeOwnCode, local: true, words: regexp.MustCompile(
		`\bpanic: runtime error: |\bnullpointerexception\b|` +
			`\bnullreferenceexception\b|` +
			`\barrayindexoutofboundsexception\b|` +
			`\btypeerror: (cannot read propert|.* is not a function)|` +
			`\battributeerror: 'nonetype' object|` +
			`\bindexerror: |\bzerodivisionerror: `)},
}

// ownSetupFailures are the modes of a unit the row explains: a crash,
// and a container the kubelet could not create or start, or whose image
// it could not pull.
var ownSetupFailures = callerFailuresAnd(detection.ModeCreateError,
	detection.ModeImagePull, modeRunContainerError)

// KubeletAnswer reports a mode read from the kubelet's own answer to the
// start of a container, not from a line the program wrote.
func KubeletAnswer(mode detection.Mode) bool {
	switch mode {
	case ModeOwnRootImage, ModeOwnMountShare, ModeOwnMissingConfig,
		ModeOwnMissingImage, ModeOwnMissingCommand, ModeOwnImagePlatform,
		ModeOwnSeccomp:
		return true
	}
	return false
}

// proofMode reports a mode whose line is proof by itself.
func proofMode(mode detection.Mode) bool {
	for _, c := range ownLogClasses {
		if c.mode == mode {
			return c.proof
		}
	}
	return false
}

// exceptionName is the class a Java or .NET program names before the
// message of its exception. The words that say what happened follow it.
var exceptionName = regexp.MustCompile(
	`^(?:[A-Za-z_][\w$]*\.)+[A-Z][\w$]*(?:Exception|Error): `)

// ownLogClassOf is the class of a line; text is the line in lower case.
func ownLogClassOf(line, text string) (ownLogClass, bool) {
	class, _, known := logclass.Classify(exceptionName.
		ReplaceAllString(line, ""))
	for _, c := range ownLogClasses {
		if (c.class == "" || known && c.class == class) &&
			c.words.MatchString(text) &&
			(c.local || !remoteAddress.MatchString(text)) {
			return c, true
		}
	}
	return ownLogClass{}, false
}

// kubeletClassOf is the class of a line in the kubelet's or the kernel's
// own words. They are read before the words of an upstream object are
// looked for: a Secret named "db-credentials" is no rejected login, and an
// image tag ("redis:99") is no port.
func kubeletClassOf(text string) (ownLogClass, bool) {
	for _, c := range ownLogClasses {
		if c.present && c.words.MatchString(text) {
			return c, true
		}
	}
	return ownLogClass{}, false
}
