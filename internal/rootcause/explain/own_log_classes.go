package explain

import (
	"regexp"
	"strings"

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
	// startup marks a class a program states as it starts: it explains
	// only a run that stopped at its start (ownLogModes).
	startup bool
	// cased marks words read in the line's own case: an environment
	// variable is written in capitals ("invalid value for PORT").
	cased bool
	// sentence marks the fixed sentence of one library or framework. It
	// is read even with words an upstream object may have caused in it:
	// a key named "db.password", or the advice to run "rails
	// credentials:edit".
	sentence bool
}

// settingNoun names a setting of the workload: a flag, a variable, an
// option or a configuration value. A request's field is none of them.
const settingNoun = `(?:flags?|env(?:ironment)?(?: variables?| vars?)?|` +
	`config(?:uration)?(?: keys?| values?| options?)?|options?|` +
	`settings?|variables?|arguments?)`

// envName is a name written as an environment variable is: capitals,
// digits and underscores, at least three of them.
const envName = `[A-Z][A-Z0-9_]+[A-Z0-9]`

// ownLogClasses are the only classes read. Each regexp holds the words
// that leave no other reading of the line.
var ownLogClasses = []ownLogClass{
	{mode: ModeOwnInvalidSetting, class: logclass.InvalidSetting,
		startup: true, words: regexp.MustCompile(
			`unknown (flag|option|argument|setting|level|key)|` +
				`flag provided but not defined|` +
				`unrecognized (flag|option|argument)|` +
				`invalid (configuration|config|flag|option|setting)|` +
				`invalid (?:value|argument)(?: "[^"]*"| '[^']*')? for ` +
				`(?:the )?"?(?:--?[a-z]|` + settingNoun + `\b)|` +
				`(?:\b` + settingNoun + `\b[^.;:]{0,60}?|` +
				`--[a-z][\w-]* )(?:is|are) required\b|` +
				`(environment variable|env var|config key|setting)\b.*` +
				`\b(not set|unset|missing)\b|` +
				`\bmissing (required )?(flag|argument|option|key|` +
				`setting|env(?:ironment)? var(?:iable)?)\b|` +
				`\bconfig(uration)? (key )?(is )?missing\b|` +
				`cannot parse|failed to parse|failed to load config`)},
	{mode: ModeOwnInvalidSetting, class: logclass.InvalidSetting,
		startup: true, cased: true, words: regexp.MustCompile(
			`(?i:invalid value)(?: "[^"]*"| '[^']*')? for ` +
				`(?:` + envName + `|--?[a-z][\w.-]*)(?:\W|$)|` +
				`(?:^|\W)` + envName + ` (?:is|are) required\b|` +
				`\bKeyError: '` + envName + `'`)},
	{mode: ModeOwnInvalidSetting, startup: true, words: regexp.MustCompile(
		`\bconnection string '[^']*' not found|` +
			`\brequires connection string '|` +
			`\bno connection string named '`)},
	// Sentences of one library or framework each: a cobra flag or an
	// envconfig key not set, a Spring placeholder or data source, a
	// parameter .NET refuses empty, the key Rails or Laravel signs with.
	{mode: ModeOwnInvalidSetting, startup: true, sentence: true,
		words: regexp.MustCompile(
			`\brequired flag\(s\) "[^"]+"(?:, "[^"]+")* not set|` +
				`\brequired key \S+ missing value\b|` +
				`\bcould not resolve placeholder '|` +
				`\bfailed to configure a datasource: '\w+' attribute ` +
				`is not specified|` +
				`\bvalue cannot be null\. \(parameter '\w*` +
				`(?:connectionstring|configuration|settings)'\)|` +
				"\\bmissing `?secret_key_base\\b|" +
				`\bno application encryption key has been specified`)},
	{mode: ModeOwnPortInUse, class: logclass.PortInUse, startup: true,
		words: regexp.MustCompile(
			`address already in use|eaddrinuse|port .* already in use|` +
				`port is already allocated`), local: true},
	{mode: ModeOwnSchema, class: logclass.MissingSchema, startup: true,
		words: regexp.MustCompile(
			`migrat(e|ion|ions)\b.*\b(failed|error|dirty)\b|` +
				`failed to (run|apply|execute) migrat|dirty database|` +
				`relation ".*" does not exist|` +
				`(table|column) .*(does not|doesn't) exist|` +
				`\bno such (table|column): |\bunknown column '|` +
				`pendingmigrationerror|migrations are pending|` +
				`schema version \d+ is (newer|older) than`)},
	// SQL Server's own sentence for a table that is not there.
	{mode: ModeOwnSchema, startup: true, words: regexp.MustCompile(
		`\binvalid object name '`)},
	{mode: ModeOwnLibrary, startup: true, words: regexp.MustCompile(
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
// The words are read in the line and in its message as the classifier
// reads it (a JSON or logfmt line's message fields, unquoted); a time a
// logger wrote is no address. A line about a lock or a deadlock is no
// schema mismatch: the table is there (statesLock).
func ownLogClassOf(line, text string) (ownLogClass, bool) {
	class, _, known := logclass.Classify(exceptionName.
		ReplaceAllString(line, ""))
	message := logclass.Message(line)
	said := strings.ToLower(message)
	remote := remoteAddress.MatchString(logTime.ReplaceAllString(text, " "))
	lock := statesLock(text)
	for _, c := range ownLogClasses {
		if c.mode == ModeOwnSchema && lock {
			continue
		}
		if (c.class == "" || known && c.class == class) &&
			(c.local || !remote) && c.saidIn(line, message, text, said) {
			return c, true
		}
	}
	return ownLogClass{}, false
}

// saidIn reports the class's words in the line or in its message, in
// lower case or, for a cased class, as written.
func (c ownLogClass) saidIn(line, message, text, said string) bool {
	if c.cased {
		return c.words.MatchString(line) || c.words.MatchString(message)
	}
	return c.words.MatchString(text) || c.words.MatchString(said)
}

// logTime is a date and time a logger writes before a line, in lower
// case: "2026-12-30t10:00:00.123z", "2026-12-30 10:00:00+00:00".
var logTime = regexp.MustCompile(`\b\d{4}-\d\d-\d\d[t ]\d\d:\d\d` +
	`(?::\d\d)?(?:[.,]\d+)?(?:z|[+-]\d\d:?\d\d)?`)

// sentenceClassOf is the class of a line that holds the fixed sentence
// of one library or framework, in the line or in its message.
func sentenceClassOf(line, text string) (ownLogClass, bool) {
	said := strings.ToLower(logclass.Message(line))
	for _, c := range ownLogClasses {
		if c.sentence && (c.words.MatchString(text) ||
			c.words.MatchString(said)) {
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
