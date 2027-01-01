package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/logclass"
)

// logLineClass is the class that half of the effects' own error lines
// state, read by the log reader when no marker names a class. The line
// is the container's own (ownLine): the reader never sees findings or
// notes, which the engine already reads. The class then goes through
// the same fits, misfits and vetoes as a marker class, and its score is
// capped below High (scorer.go), so a cause read from a line is told as
// likely and never changes a cause the markers name.
func (v *view) logLineClass(
	effects []inventory.EntityID,
) (errorClass, bool) {
	if v.s.NoLogLines {
		return errorClass{}, false
	}
	named := map[string]int{}
	byName := map[string]errorClass{}
	for _, effect := range effects {
		e, ok := v.s.Model.Entity(effect)
		if !ok {
			continue
		}
		line := ownLine(e)
		if line == "" {
			continue
		}
		class, ok := classOfLine(line)
		if !ok {
			continue
		}
		named[class.name]++
		byName[class.name] = class
	}
	// Two classes that each name half of the effects are no answer.
	var found []errorClass
	for name, n := range named {
		if n*2 >= len(effects) {
			found = append(found, byName[name])
		}
	}
	if len(found) != 1 {
		return errorClass{}, false
	}
	return found[0], true
}

// classOfLine maps what the log reader names to the scorer's classes.
// A port in use has no class here: the engine reads those errors in its
// own way (replica_split_node.go).
func classOfLine(line string) (errorClass, bool) {
	name, _, ok := logclass.Classify(line)
	if !ok {
		return errorClass{}, false
	}
	if !hasContext(name, strings.ToLower(line)) {
		return errorClass{}, false
	}
	switch name {
	case logclass.Connection:
		return connectionClass, true
	case logclass.InvalidSetting:
		return invalidSettingClass, true
	case logclass.RejectedCredentials:
		return rejectedCredentialsClass, true
	case logclass.MissingSchema:
		return missingSchemaClass, true
	case logclass.FullDisk:
		return fullDiskClass, true
	case logclass.Forbidden:
		return forbiddenClass, true
	case logclass.ProgramDefect:
		return programDefect, true
	case logclass.Certificate:
		if strings.Contains(strings.ToLower(line), "expire") {
			return expiredCertificateClass, true
		}
		return rejectedCertificateClass, true
	}
	return errorClass{}, false
}

// hasContext reports a line that carries the words its class needs to
// be told safely. A class that names a Kubernetes API request needs the
// API in the line, a missing database object needs a database and no
// lock, and a setting is not a Kubernetes object that cannot be found;
// a file that cannot be opened is none of them.
func hasContext(name logclass.Class, line string) bool {
	switch name {
	case logclass.Forbidden:
		// Istio says "RBAC" of its own policy, not of the API server's.
		return !rbacDenied.MatchString(line) &&
			hasAnyWord(line, "serviceaccount", "rbac", "clusterrole",
				"apiserver", "api server",
				"cannot get resource", "cannot list resource",
				"cannot watch resource", "cannot create resource",
				"cannot update resource", "cannot patch resource",
				"cannot delete resource")
	case logclass.MissingSchema:
		return !statesLock(line) &&
			hasAnyWord(line, "relation", "table", "column", "sql",
				"postgres", "postgresql", "mysql", "database",
				"migration", "orm")
	case logclass.InvalidSetting:
		return !(strings.Contains(line, "not found") &&
			hasAnyWord(line, "configmap", "secret", "serviceaccount"))
	}
	return true
}

// statesLock reports a line that says an object is locked or that a
// transaction deadlocked: "report table is locked", "could not obtain
// lock on relation". The object is there, so nothing in the schema is
// missing. A line that also says an object does not exist (a table
// named "locks") is read as it says. line is in lower case.
func statesLock(line string) bool {
	return hasAnyWord(line, "lock", "locks", "locked", "deadlock",
		"deadlocked") && !hasAnyWord(line, "does not exist",
		"doesn't exist", "no such", "unknown column", "not found",
		"invalid object name")
}

// hasAnyWord reports a whole word or phrase of words in line: "orm"
// is not in "format", "table" is not in "unstable".
func hasAnyWord(line string, words ...string) bool {
	for _, w := range words {
		for at := 0; ; {
			i := strings.Index(line[at:], w)
			if i < 0 {
				break
			}
			start, end := at+i, at+i+len(w)
			if !wordChar(line, start-1) && !wordChar(line, end) {
				return true
			}
			at = start + 1
		}
	}
	return false
}

// wordChar reports a letter, digit or underscore at i; out of range is
// none.
func wordChar(s string, i int) bool {
	if i < 0 || i >= len(s) {
		return false
	}
	c := s[i]
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' ||
		c >= 'A' && c <= 'Z'
}
