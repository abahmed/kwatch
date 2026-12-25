package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

func TestOwnLogModeReadsFixedSentences(t *testing.T) {
	for line, mode := range map[string]detection.Mode{
		"System.InvalidOperationException: The ConnectionString " +
			"property: connection string 'Default' not found": ModeOwnInvalidSetting,
		"Error: Cannot find module 'express'":             ModeOwnLibrary,
		"ModuleNotFoundError: No module named 'requests'": ModeOwnLibrary,
		"/app/run: error while loading shared libraries: " +
			"libssl.so.3: cannot open shared object file": ModeOwnLibrary,
		"failed to list *v1beta1.CronJob: the server could not find " +
			"the requested resource": ModeOwnUnservedAPI,
		"exec /app/run: exec format error": ModeOwnBinary,
		"org.springframework.boot.web.server.PortInUseException: Port " +
			"8080 is already in use": ModeOwnPortInUse,
		"sh: fork: retry: Resource temporarily " +
			"unavailable": ModeOwnThreads,
		"sqlite3.DatabaseError: database disk image is " +
			"malformed": ModeOwnDataFiles,
		"FATAL: database files are incompatible with " +
			"server": ModeOwnDataFiles,
		"It may not be safe to bootstrap the cluster from " +
			"this node": ModeOwnClusterState,
		"container has runAsNonRoot and image will run as " +
			"root": ModeOwnRootImage,
		"path /sys is mounted on /sys but it is not a shared " +
			"mount": ModeOwnMountShare,
		`configmap "app" not found`: ModeOwnMissingConfig,
		"couldn't find key TOKEN in Secret " +
			"shop/api": ModeOwnMissingConfig,
		"rpc error: code = NotFound desc = failed to pull and unpack " +
			"image \"r.example/api:9\"": ModeOwnMissingImage,
		"rpc error: code = NotFound desc = failed to pull and unpack " +
			"image \"r.example/api:9\": no match for platform in " +
			"manifest: not found": ModeOwnImagePlatform,
		"failed to generate seccomp spec opts: cannot load seccomp " +
			"profile \"/var/lib/kubelet/seccomp/audit.json\": open " +
			"/var/lib/kubelet/seccomp/audit.json: no such file or " +
			"directory": ModeOwnSeccomp,
		"panic: runtime error: invalid memory address or nil pointer " +
			"dereference": ModeOwnCode,
		"Exception in thread \"main\" java.lang.NullPointerException " +
			"at Main.run(Main.java:42)": ModeOwnCode,
		"TypeError: Cannot read properties of undefined (reading " +
			"'id')": ModeOwnCode,
		"AttributeError: 'NoneType' object has no attribute " +
			"'cart'": ModeOwnCode,
	} {
		if got, ok := OwnLogMode(line); !ok || got != mode {
			t.Errorf("%q: got %q (%v), want %q", line, got, ok, mode)
		}
	}
}

// Lines close to a fixed sentence that say something else.
func TestOwnLogModeLeavesLookAlikes(t *testing.T) {
	for _, line := range []string{
		"warning: user record not found",
		`GET /api: configmap "app" not found, using defaults`,
		"module initialised",
		"PANIC: could not read block 12 in file \"base/1\": Input/output error",
		"cache directory is corrupt",
		"rpc error: code = NotFound desc = no such order",
		"failed to pull image \"r.example/api:9\": 401 unauthorized",
		"java.lang.OutOfMemoryError: Java heap space",
		"panic: dial tcp 10.0.0.5:5432: connect: connection refused",
		"KeyError: 'DATABASE_URL'",
		"couldn't get secret db: failed to decrypt data: no matching key",
	} {
		if mode, ok := OwnLogMode(line); ok {
			t.Errorf("%q was read as %q", line, mode)
		}
	}
}

// One replica of a StatefulSet may hold damaged data of its own while
// the others serve; a missing library cannot fail one replica only.
func TestOwnLogOrdinalDataMayFailAlone(t *testing.T) {
	for line, want := range map[string]bool{
		"database files are corrupt":       true,
		"Error: Cannot find module 'pg'":   false,
		"exec /app/run: exec format error": false,
	} {
		f := newFixture(t)
		id := containerOf(f.workload("data", "db", 3)[0])
		f.fail(id, detection.ModeCrashLoop, failingH, 2, line)
		c, ok := f.explain().CauseOf(id)
		if got := ok && c.Row == OwnLogRow; got != want {
			t.Errorf("%q: own-log cause = %v, want %v", line, got, want)
		}
	}
}

// The kubelet's answer explains a container that never started, and a
// ConfigMap kwatch can see to be missing is still blamed by name.
func TestOwnLogReadsTheKubeletAnswer(t *testing.T) {
	f := newFixture(t)
	var id inventory.EntityID
	for _, pod := range f.workload("shop", "api", 2) {
		id = containerOf(pod)
		f.fail(id, detection.ModeCreateErrorConfig, failingH, 2,
			"container has runAsNonRoot and image will run as root")
	}
	c := requireCause(t, f.explain(), id, "deployment/shop/api")
	if c.Row != OwnLogRow || c.Mode != ModeOwnRootImage {
		t.Fatalf("cause = %s %s", c.Row, c.Mode)
	}
	if !KubeletAnswer(c.Mode) || KubeletAnswer(ModeOwnLibrary) {
		t.Fatal("the source of the line is told wrong")
	}
}
