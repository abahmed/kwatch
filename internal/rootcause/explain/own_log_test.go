package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const (
	envLine       = "Error: required environment variable STRIPE_KEY is not set"
	flagLine      = "invoicer: error: unknown flag --port"
	portLine      = "listen tcp :9102: bind: address already in use"
	migrationLine = "error: migration 0042_add_invoice_owner failed: " +
		"column \"owner_id\" does not exist"
)

// crashAll makes every one of n replicas of workload crash with line.
func crashAll(
	f *fixture, namespace, name string, n int, line string,
) []inventory.EntityID {
	var containers []inventory.EntityID
	for _, pod := range f.workload(namespace, name, n) {
		id := containerOf(pod)
		f.fail(id, detection.ModeCrashLoop, failingH, 2, line)
		containers = append(containers, id)
	}
	return containers
}

var ownLogRowCases = []rowCase{
	{row: OwnLogRow, want: "deployment/shop/api",
		build: func(f *fixture) inventory.EntityID {
			return crashAll(f, "shop", "api", 2, flagLine)[0]
		}},
}

func TestOwnLogModeReadsOnlyUnambiguousClasses(t *testing.T) {
	want := map[string]detection.Mode{
		flagLine:                             ModeOwnInvalidSetting,
		portLine:                             ModeOwnPortInUse,
		migrationLine:                        ModeOwnSchema,
		envLine:                              ModeOwnInvalidSetting,
		"panic: invalid configuration value": ModeOwnInvalidSetting,
		"ERROR: relation \"orders\" does not exist": ModeOwnSchema,
	}
	for line, mode := range want {
		if got, ok := OwnLogMode(line); !ok || got != mode {
			t.Errorf("%q: got %q (%v), want %q", line, got, ok, mode)
		}
	}
}

// Lines an object outside the workload may have caused, or that the
// class's own words do not hold, are never read.
func TestOwnLogModeLeavesWhatUpstreamMayHaveCaused(t *testing.T) {
	for _, line := range []string{
		"dial tcp 10.0.3.4:5432: connect: connection refused",
		"fatal: invalid configuration: cannot reach db at db:5432",
		"fatal: invalid configuration: https://config.example.com " +
			"answered 503",
		"x509: certificate signed by unknown authority",
		"FATAL: password authentication failed for user orders",
		"open /etc/app/token: permission denied",
		"Error: queue consumer: unexpected message schema version 7",
		"panic: nil pointer dereference",
		"failed to bind :443",
		"hello world",
		"",
	} {
		if mode, ok := OwnLogMode(line); ok {
			t.Errorf("%q was read as %q", line, mode)
		}
	}
}

// A migration that fails on a lock or a deadlock meets tables that are
// there: no schema mismatch is read. One that names a missing object
// still is, even when the object is named like a lock.
func TestOwnLogModeReadsNoSchemaInALock(t *testing.T) {
	for line, want := range map[string]bool{
		"error: migration failed: could not obtain lock on table " +
			"orders": false,
		"error: migration 0043 failed: deadlock detected": false,
		"Error: migration error: Lock wait timeout exceeded; try " +
			"restarting transaction": false,
		"error: migration 0044 failed: table locks does not exist": true,
		"error: Invalid object name 'locks'.":                      true,
		migrationLine:                                              true,
	} {
		mode, ok := OwnLogMode(line)
		if got := ok && mode == ModeOwnSchema; got != want {
			t.Errorf("%q: schema = %v (%q), want %v", line, got, mode,
				want)
		}
	}
}

// A port in the line is the process's own listener for a port class,
// never a service it talked to.
func TestOwnLogModeKeepsOwnAddressOfPortClass(t *testing.T) {
	line := "listen tcp 0.0.0.0:9100: bind: address already in use"
	if mode, ok := OwnLogMode(line); !ok || mode != ModeOwnPortInUse {
		t.Fatalf("got %q (%v)", mode, ok)
	}
}

func TestOwnLogCauseIsLikelyNotHigh(t *testing.T) {
	for _, line := range []string{flagLine, portLine, migrationLine} {
		f := newFixture(t)
		id := crashAll(f, "shop", "api", 2, line)[0]
		c := requireCause(t, f.explain(), id, "deployment/shop/api")
		if c.Row != OwnLogRow {
			t.Fatalf("%q: row = %s", line, c.Row)
		}
		if c.Confidence < ConfidenceLikely || c.Confidence >= ConfidenceHigh {
			t.Errorf("%q: confidence = %.2f, want likely", line,
				c.Confidence)
		}
	}
}

// One healthy replica says the line is about where the others run, not
// about the program: the cause is not read.
func TestOwnLogNeedsEverySiblingToFail(t *testing.T) {
	f := newFixture(t)
	pods := f.workload("shop", "api", 2)
	f.fail(containerOf(pods[0]), detection.ModeCrashLoop, failingH, 2,
		portLine)
	if c, ok := f.explain().CauseOf(containerOf(pods[0])); ok &&
		c.Row == OwnLogRow {
		t.Fatalf("a partial failure was blamed on the log: %v", c.Root)
	}
}

func TestOwnLogStaysOffWithoutLogLines(t *testing.T) {
	f := newFixture(t)
	id := crashAll(f, "shop", "api", 2, flagLine)[0]
	s := f.snapshot()
	s.NoLogLines = true
	if c, ok := Explain(s).CauseOf(id); ok && c.Row == OwnLogRow {
		t.Fatalf("read the log with log lines turned off: %v", c.Root)
	}
}

// Two units of the workload that say different things name no class.
func TestOwnLogUnitsMustAgree(t *testing.T) {
	f := newFixture(t)
	pods := f.workload("shop", "api", 1)
	id := containerOf(pods[0])
	f.fail(id, detection.ModeCrashLoop, failingH, 2, flagLine)
	f.findings[id] = append(f.findings[id], detection.Finding{Entity: id,
		Mode: detection.ModeCrashLoop, Health: failingH,
		Evidence: []detection.Evidence{{Label: "error", Value: portLine}}})
	if c, ok := f.explain().CauseOf(id); ok && c.Row == OwnLogRow {
		t.Fatalf("two classes of one unit named %s", c.Mode)
	}
}

func TestOwnLogRecordQuotesTheLine(t *testing.T) {
	f := newFixture(t)
	id := crashAll(f, "shop", "api", 2, flagLine)[0]
	s := f.snapshot()
	c := requireCause(t, Explain(s), id, "deployment/shop/api")
	rec := s.Record(c)
	if rec.SharedError != flagLine || rec.Mode != ModeOwnInvalidSetting {
		t.Fatalf("record = %q, mode %s", rec.SharedError, rec.Mode)
	}
}

// An edit of an object the workload uses outranks the line: the line
// only says how the pods fail on it.
func TestOwnLogLosesToAnUpstreamChange(t *testing.T) {
	f, config := logLineConfig(t, flagLine)
	pod := f.workload("shop", "api", 2)[0]
	c, ok := f.explain().CauseOf(containerOf(pod))
	if !ok || c.Root != config || c.Row == OwnLogRow {
		t.Fatalf("cause = %v row %s (ok %v), want the changed config",
			c.Root, c.Row, ok)
	}
}

// A unit that reads a ConfigMap kwatch cannot see may have been broken
// by it: the line "invalid configuration" is not read as the cause. A
// line of another class is not about configuration, so it still is.
func TestOwnLogLeavesInvalidSettingWhenConfigIsHidden(t *testing.T) {
	for line, want := range map[string]bool{
		flagLine: false, portLine: true,
	} {
		f := newFixture(t)
		pods := f.workload("shop", "api", 2)
		ref := inventory.CoreID(kube.KindConfigMap, "shop", "api-config")
		var id inventory.EntityID
		for _, pod := range pods {
			f.relate(pod, inventory.References, ref)
			id = containerOf(pod)
			f.fail(id, detection.ModeCrashLoop, failingH, 2, line)
		}
		s := f.snapshot()
		s.Verifiable = func(k inventory.Kind) bool {
			return k != kube.KindConfigMap
		}
		c, ok := Explain(s).CauseOf(id)
		if got := ok && c.Row == OwnLogRow; got != want {
			t.Errorf("%q: own-log cause = %v, want %v", line, got, want)
		}
	}
}
