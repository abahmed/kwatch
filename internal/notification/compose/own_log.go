package compose

import (
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// ownLogCause reports a cause read from the workload's own log line
// (explain.OwnLogRow).
func ownLogCause(cause *rootcause.CauseRecord) bool {
	return cause != nil && cause.Rule == explain.OwnLogRow
}

// ownLogClassWords say what the log line says is wrong, by the class
// of the line.
var ownLogClassWords = map[string]string{
	string(explain.ModeOwnInvalidSetting): "its configuration is invalid",
	string(explain.ModeOwnPortInUse): "a port it listens on is " +
		"already in use",
	string(explain.ModeOwnSchema): "its database schema does not match " +
		"what the code expects",
	string(explain.ModeOwnLibrary): "its image lacks a library it needs",
	string(explain.ModeOwnUnservedAPI): "it uses an API version this " +
		"cluster does not serve",
	string(explain.ModeOwnBinary): "its program file cannot run on " +
		"this node",
	string(explain.ModeOwnThreads): "it cannot start another thread",
	string(explain.ModeOwnDataFiles): "its data files are damaged or " +
		"from another version",
	string(explain.ModeOwnClusterState): "its volume holds the state of " +
		"another cluster",
	string(explain.ModeOwnRootImage): "its image runs as root and " +
		"runAsNonRoot forbids it",
	string(explain.ModeOwnMountShare): "it needs a shared mount the node " +
		"does not have",
	string(explain.ModeOwnMissingConfig): "it refers to configuration " +
		"that does not exist",
	string(explain.ModeOwnMissingImage): "its registry does not have " +
		"the image",
	string(explain.ModeOwnMissingCommand): "its image does not have the " +
		"command it runs",
	string(explain.ModeOwnCode): "its own code crashed",
	string(explain.ModeOwnImagePlatform): "its image is not built for " +
		"the CPU of its node",
	string(explain.ModeOwnSeccomp): "its seccomp profile is not on " +
		"the node",
}

// ownLogWords is the clause of an own-log cause about its workload:
// "its configuration is invalid (from its log: "…")".
func ownLogWords(cause *rootcause.CauseRecord) string {
	words, ok := ownLogClassWords[string(cause.Mode)]
	if !ok {
		words = "its own setup is wrong"
	}
	if cause.SharedError == "" {
		return words
	}
	return words + " (from its log: " + quoted(cause.SharedError) + ")"
}

// ownLogClassNames name the class of an own-log cause in the sentence
// that tells it: "Likely cause: invalid configuration (log: …)."
var ownLogClassNames = map[string]string{
	string(explain.ModeOwnInvalidSetting): "invalid configuration",
	string(explain.ModeOwnPortInUse):      "a port already in use",
	string(explain.ModeOwnSchema): "a database schema the code " +
		"does not match",
	string(explain.ModeOwnLibrary): "a library missing from the image",
	string(explain.ModeOwnUnservedAPI): "an API version this cluster " +
		"does not serve",
	string(explain.ModeOwnBinary): "a program file this node cannot " +
		"run (built for another CPU, or a script without #!)",
	string(explain.ModeOwnThreads):   "a limit on threads or processes",
	string(explain.ModeOwnDataFiles): "damaged or incompatible data files",
	string(explain.ModeOwnClusterState): "cluster state on its volume " +
		"that does not match",
	string(explain.ModeOwnRootImage): "an image that runs as root under " +
		"runAsNonRoot",
	string(explain.ModeOwnMountShare): "a host mount that is not shared",
	string(explain.ModeOwnMissingConfig): "a reference to configuration " +
		"that does not exist",
	string(explain.ModeOwnMissingImage): "an image its registry does " +
		"not have",
	string(explain.ModeOwnMissingCommand): "a command the image does " +
		"not have",
	string(explain.ModeOwnCode): "a bug in the program's own code",
	string(explain.ModeOwnImagePlatform): "an image that is not built " +
		"for this node's CPU",
	string(explain.ModeOwnSeccomp): "a seccomp profile that is not on " +
		"the node",
}

// ownLogSentences tell an own-log cause the way a class read from a
// log line is told, with the line it was read from. The cause is
// likely, never certain, so the sentence says so whatever the score.
func ownLogSentences(f caseFacts, said string) []sentence {
	if f.noLogLines {
		return nil
	}
	cause := f.p.Cause
	name, ok := ownLogClassNames[string(cause.Mode)]
	if !ok {
		return nil
	}
	if cause.SharedError != "" {
		said = cause.SharedError
	}
	if _, told := archLead(f); told {
		// The lead says it already: the line is its proof.
		return []sentence{{part: partProof, weight: weightError,
			text: errorIntro(f) + " " + quoted(said) + "."}}
	}
	if said == "" {
		return []sentence{{part: partCause, weight: 100,
			text: LikelyCausePrefix + name + "."}}
	}
	source := "log"
	if explain.KubeletAnswer(cause.Mode) {
		source = "error"
	}
	return []sentence{{part: partCause, weight: 100, text: LikelyCausePrefix +
		name + " (" + source + ": " + quoted(said) + ").",
		cut: LikelyCausePrefix + name + "."}}
}

// keptLogCause tells an own-log cause from the line it was read from,
// when the run that logged it was replaced by one whose log is not read
// yet: the cause still holds.
func keptLogCause(f caseFacts) []sentence {
	if !ownLogCause(f.p.Cause) || f.p.Cause.SharedError == "" {
		return nil
	}
	return ownLogSentences(f, "")
}
