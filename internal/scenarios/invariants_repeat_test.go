package scenarios

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// I6: a message says each sentence once. A clause that repeats another
// clause of the same message, word for word or as its tail ("… because
// claim data is restored from the snapshot whose deletion waits for it;
// it is restored from a snapshot whose deletion waits for it"), is one
// sentence said twice. Articles and a leading "it" or "they" do not
// count, nor does quoted text, which is the cluster's own.

// minRepeatWords is the shortest clause, in counted words, whose repeat
// is a sentence said twice: shorter ones ("is failing") recur as parts
// of different sentences.
const minRepeatWords = 5

var clauseWordRe = regexp.MustCompile(`[a-z0-9][a-z0-9'./:_-]*`)

// clauseWords are the words of a clause that carry what it says.
func clauseWords(clause string) []string {
	var out []string
	for _, w := range clauseWordRe.FindAllString(
		strings.ToLower(clause), -1) {
		w = strings.TrimRight(w, ".:")
		switch {
		case w == "a" || w == "an" || w == "the":
		case len(out) == 0 && (w == "it" || w == "its" || w == "they" ||
			w == "their"):
		default:
			out = append(out, w)
		}
	}
	return out
}

// holdsRun reports whether words holds run as consecutive words.
func holdsRun(words, run []string) bool {
	for i := 0; i+len(run) <= len(words); i++ {
		if slices.Equal(words[i:i+len(run)], run) {
			return true
		}
	}
	return false
}

func checkRepeatedSentence(m invMsg) []invViolation {
	clauses := sentences(m.own())
	words := make([][]string, len(clauses))
	for i, c := range clauses {
		words[i] = clauseWords(c)
	}
	for i, a := range words {
		for j, b := range words {
			if i == j || len(b) < minRepeatWords || len(b) > len(a) ||
				len(b) == len(a) && j < i || !holdsRun(a, b) {
				continue
			}
			return []invViolation{{"I6.repeated-sentence",
				"says " + quoteClause(clauses[j]) + " twice"}}
		}
	}
	return nil
}

func quoteClause(s string) string { return "\"" + s + "\"" }

func TestInvariantRepeatedSentence(t *testing.T) {
	t.Parallel()
	lead := "VolumeSnapshot nightly in shop is stuck deleting because " +
		"volume claim data is restored from the snapshot whose deletion " +
		"waits for it"
	assertCaught(t, "I6.repeated-sentence",
		notify(lead+"; it is restored from a snapshot whose deletion "+
			"waits for it."),
		notify(lead+". To see why, run kubectl describe pvc data -n shop"))
	assertCaught(t, "I6.repeated-sentence",
		notify("api in shop keeps crashing. Its node is healthy and "+
			"unchanged. Its node is healthy and unchanged."),
		notify("api in shop keeps crashing. Its node is healthy and "+
			"unchanged."))
	// Listed problems share a state, not a sentence; quoted text is
	// the cluster's own.
	assertCaught(t, "I6.repeated-sentence",
		notify("api in shop is not ready because node n1 is out of "+
			"memory; node n1 is out of memory."),
		notify("Service a in shop has been waiting 5 min for a load "+
			"balancer: no controller has acted on it. Service b in shop "+
			"has been waiting 5 min for a load balancer: no controller "+
			`has acted on it. a fails with "no such host db-a in shop". `+
			`b fails with "no such host db-a in shop".`))
}
