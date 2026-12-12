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
