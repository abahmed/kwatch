package explain

import "testing"

func TestLikelyCauseTellsWhatAStoreAnswered(t *testing.T) {
	for line, want := range map[string]string{
		"error: cache write failed: OOM command not allowed when used " +
			"memory > 'maxmemory'.": "the Redis it writes to is at its " +
			"memory limit",
		"FATAL:  sorry, too many clients already": "the database it " +
			"calls takes no more connections",
	} {
		if got, ok := LikelyCause(line); !ok || got != want {
			t.Errorf("LikelyCause(%q) = %q, %v", line, got, ok)
		}
	}
	for _, w := range storeWords {
		if storeAnswers[w.class] == "" {
			t.Errorf("%s has no words", w.class)
		}
	}
}

// A table that is locked, or a transaction that deadlocked, is there:
// nothing in the schema is missing, though the log reader names the
// line so.
func TestLikelyCauseReadsNoMissingSchemaInALock(t *testing.T) {
	for _, line := range []string{
		"error: report table is locked",
		"table orders is locked",
		"sqlite3.OperationalError: database is locked",
		`error: could not obtain lock on relation "orders"`,
	} {
		if got, ok := LikelyCause(line); ok {
			t.Errorf("LikelyCause(%q) = %q, want no cause", line, got)
		}
	}
	// A missing table is still read as one.
	if got, ok := classOfLine("orm: no such table"); !ok ||
		got.name != missingSchemaClass.name {
		t.Errorf("classOfLine(missing table) = %q, %v", got.name, ok)
	}
}
