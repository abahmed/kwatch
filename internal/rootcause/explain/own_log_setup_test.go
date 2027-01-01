package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Short names for the modes the tables below expect.
const (
	logSet    = ModeOwnInvalidSetting
	logSchema = ModeOwnSchema
)

// A request that fails validation, or a warning at start-up, is no
// setting of the workload: "invalid value for" and "is required" count
// only for a flag, a variable or a configuration value.
func TestOwnLogLeavesRequestValidationAndWarnings(t *testing.T) {
	for _, line := range []string{
		"ERROR invalid value for field quantity: -1",
		"ERROR order 123: email is required",
		"Error: User input invalid value for 'age'",
		"WARN Environment variable SENTRY_DSN not set; " +
			"error reporting disabled",
		`level=warn msg="config key FEATURE_X is missing, using default"`,
	} {
		if mode, ok := OwnLogMode(line); ok {
			t.Errorf("%q was read as %q", line, mode)
		}
	}
}

// The same words about a flag, a variable or a configuration value are
// still a setting of the workload.
func TestOwnLogReadsSettingNamedInvalidOrRequired(t *testing.T) {
	for _, line := range []string{
		`Error: invalid value for --mode: "fast"`,
		`panic: invalid value for PORT: strconv.Atoi: parsing "abc": ` +
			`invalid syntax`,
		`invalid value "abc" for flag -port: parse error`,
		"fatal: flag --listen-port is required",
		"error: the following arguments are required: --config",
		"panic: DATABASE_URL environment variable is required",
	} {
		if mode, ok := OwnLogMode(line); !ok ||
			mode != ModeOwnInvalidSetting {
			t.Errorf("%q: got %q (%v), want an invalid setting",
				line, mode, ok)
		}
	}
}

// A logger writes the time before its words. The time is no address
// of a service the program talked to.
func TestOwnLogReadsPastTheTimestamp(t *testing.T) {
	for line, want := range map[string]detection.Mode{
		"2026-12-30T10:00:00Z FATAL required environment variable " +
			"DATABASE_URL is not set": logSet,
		`time=2026-12-30T10:00:00.000Z level=ERROR msg="required ` +
			`environment variable DATABASE_URL is not set"`: logSet,
		`{"time":"2026-12-30T10:00:00.123Z","level":"error","msg":` +
			`"required environment variable DATABASE_URL is not set"}`: logSet,
		`{"@timestamp":"2026-12-30T10:00:00.123+00:00","level":"ERROR",` +
			`"message":"pq: relation \"orders\" does not exist"}`: logSchema,
		`2026-12-30T10:00:00Z ERROR pq: relation "orders" does not ` +
			`exist`: logSchema,
	} {
		if got, ok := OwnLogMode(line); !ok || got != want {
			t.Errorf("%q: got %q (%v), want %q", line, got, ok, want)
		}
	}
}

// logrus and zap put the context in msg and the error in error= or
// err=: both are read.
func TestOwnLogReadsTheLogfmtErrorField(t *testing.T) {
	for line, want := range map[string]detection.Mode{
		`level=fatal msg="failed to start server" error="required ` +
			`environment variable DATABASE_URL is not set"`: logSet,
		`level=fatal msg="startup failed" err="listen tcp :8080: ` +
			`bind: address already in use"`: ModeOwnPortInUse,
	} {
		if got, ok := OwnLogMode(line); !ok || got != want {
			t.Errorf("%q: got %q (%v), want %q", line, got, ok, want)
		}
	}
}

// Start-up failures as common frameworks and clients word them.
func TestOwnLogReadsCommonSetupErrors(t *testing.T) {
	for line, want := range map[string]detection.Mode{
		`Error: required flag(s) "config" not set`:             logSet,
		"panic: required key DATABASE_URL missing value":       logSet,
		"Error: Missing required environment variable: DB_URL": logSet,
		"KeyError: 'DATABASE_URL'":                             logSet,
		`java.lang.IllegalArgumentException: Could not resolve ` +
			`placeholder 'db.url' in value "${db.url}"`: logSet,
		"Failed to configure a DataSource: 'url' attribute is not " +
			"specified and no embedded datasource could be " +
			"configured.": logSet,
		"System.ArgumentNullException: Value cannot be null. " +
			"(Parameter 'connectionString')": logSet,
		"Missing `secret_key_base` for 'production' environment, set " +
			"this string with `bin/rails credentials:edit` " +
			"(ArgumentError)": logSet,
		"Microsoft.Data.SqlClient.SqlException (0x80131904): Invalid " +
			"object name 'dbo.Orders'.": logSchema,
		"sqlite3.OperationalError: no such table: orders":            logSchema,
		"Error 1054 (42S22): Unknown column 'email' in 'field list'": logSchema,
		"ActiveRecord::PendingMigrationError: Migrations are pending. " +
			"To resolve this issue, run: bin/rails db:migrate": logSchema,
	} {
		if got, ok := OwnLogMode(line); !ok || got != want {
			t.Errorf("%q: got %q (%v), want %q", line, got, ok, want)
		}
	}
}

// A KeyError on a key that is no variable name is a bug in the code,
// not a setting.
func TestOwnLogLeavesKeyErrorOfData(t *testing.T) {
	for _, line := range []string{"KeyError: 'user_id'", "KeyError: 0"} {
		if mode, ok := OwnLogMode(line); ok {
			t.Errorf("%q was read as %q", line, mode)
		}
	}
}

// crashAfter makes both replicas of workload api crash with line after
// their last run lasted ran.
func crashAfter(
	f *fixture, line string, ran time.Duration,
) inventory.EntityID {
	var first inventory.EntityID
	for i, pod := range f.workload("shop", "api", 2) {
		c := containerOf(pod)
		f.observe(c, map[string]inventory.Value{
			kube.AttrLastErrorLine: inventory.Text(line),
			kube.AttrLastExitCode:  inventory.Number(2),
			kube.AttrRestarts:      inventory.Number(3),
			kube.AttrLastStarted:   inventory.Time(t0),
			kube.AttrLastFinished:  inventory.Time(t0.Add(ran))})
		f.failError(c, detection.ModeCrashLoop, line)
		if i == 0 {
			first = c
		}
	}
	return first
}

// A setup that is wrong stops a program at its start. A run that served
// for an hour stopped for something else, whatever line the log held
// first; a run that stopped at once is read as before.
func TestOwnLogSetupNeedsARunThatStoppedAtStart(t *testing.T) {
	for _, tc := range []struct {
		line string
		ran  time.Duration
		want bool
	}{
		{"2026/12/30 10:05:11 ERROR invalid value for field " +
			"quantity: -1", time.Hour, false},
		{envLine, time.Hour, false},
		{portLine, time.Hour, false},
		{envLine, 10 * time.Second, true},
	} {
		f := newFixture(t)
		id := crashAfter(f, tc.line, tc.ran)
		c, ok := f.explain().CauseOf(id)
		if got := ok && c.Row == OwnLogRow; got != tc.want {
			t.Errorf("%q after %v: own-log cause = %v (%s %s), "+
				"want %v", tc.line, tc.ran, got, c.Row, c.Mode, tc.want)
		}
	}
}
