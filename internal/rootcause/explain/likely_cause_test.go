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
