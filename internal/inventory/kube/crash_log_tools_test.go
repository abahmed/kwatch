package kube

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// What shells, small tools and Python print when they fail, as their
// containers logged it.
func TestFirstErrorLineReadsToolsAndPython(t *testing.T) {
	for _, tc := range []struct{ name, log, want string }{
		{"cp", "seeding schema\ncp: can't stat '/seed/s.sql': No such " +
			"file or directory",
			"cp: can't stat '/seed/s.sql': No such file or directory"},
		{"read-only", "sh: can't create /var/run/w.pid: Read-only file " +
			"system\nstarting worker",
			"sh: can't create /var/run/w.pid: Read-only file system"},
		{"nslookup", "checking\nServer: 10.43.0.10\n** server can't " +
			"find db.data.svc.cluster.local: NXDOMAIN",
			"** server can't find db.data.svc.cluster.local: NXDOMAIN"},
		{"pg_isready", "attempt 1: waiting\ndb-primary:5432 - no response",
			"db-primary:5432 - no response"},
		{"an error beats a complaint", "sed: a.conf: No such file or " +
			"directory\nERROR: giving up", "ERROR: giving up"},
		{"healthy", "optional.conf is loaded\nready", ""},
		{"python source is not the error", "Traceback (most recent call " +
			"last):\nFile \"/a/decoder.py\", line 356, in raw_decode\n" +
			"raise JSONDecodeError(\"Expecting value\", s, err.value)\n" +
			"json.decoder.JSONDecodeError: Expecting value: line 1",
			"json.decoder.JSONDecodeError: Expecting value: line 1"},
		{"python without source", "Traceback (most recent call last):\n" +
			"File \"<string>\", line 1, in <module>\n" +
			"FileNotFoundError: No such file: '/etc/app.json'",
			"FileNotFoundError: No such file: '/etc/app.json'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want,
				FirstErrorLine(strings.Split(tc.log, "\n")))
		})
	}
}
