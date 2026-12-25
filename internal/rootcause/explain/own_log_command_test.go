package explain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
)

func TestMissingCommandIsReadFromTheRuntimeAndTheShell(t *testing.T) {
	for line, want := range map[string]detection.Mode{
		`exec: "wge": executable file not found in $PATH`: ModeOwnMissingCommand,
		"sh: exec: line 0: /opt/app/export: not found":    ModeOwnMissingCommand,
		"/bin/sh: 1: serve: not found":                    ModeOwnMissingCommand,
		"bash: line 1: serve: command not found":          ModeOwnMissingCommand,
		"user 42 not found":                               "",
	} {
		got, _ := OwnLogMode(line)
		assert.Equal(t, want, got, line)
	}
}
