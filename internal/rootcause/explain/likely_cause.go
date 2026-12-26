package explain

import "github.com/abahmed/kwatch/internal/inventory/kube"

// storeAnswers say what a store told its caller, by the state it is in.
// The words are the server's own, so they hold whatever store it is.
var storeAnswers = map[kube.StoreClass]string{
	kube.StoreReadOnly: "the database it writes to takes no writes",
	kube.StoreFull:     "the database it calls takes no more connections",
	kube.StoreNoMemory: "the Redis it writes to is at its memory limit",
	kube.StoreCannotSave: "the Redis it writes to cannot save to disk " +
		"and takes no writes",
	kube.StoreReplicaCut: "the Redis replica it reads has lost its " +
		"primary",
	kube.StoreBlocksPublish: "the broker it publishes to is low on " +
		"memory or disk",
	kube.StoreFewReplicas: "too few Kafka replicas are in step to take " +
		"a message",
	kube.StoreNoLeader: "the Kafka partition it uses has no leader",
}

// LikelyCause is what a line says is wrong when no marker names it, as a
// message words a likely cause: the state a store answered with, or the
// class the log reader finds ("credentials the server rejects"). It is
// false when a marker names the line.
func LikelyCause(line string) (string, bool) {
	for _, w := range storeWords {
		if w.line.MatchString(line) {
			return storeAnswers[w.class], true
		}
	}
	for _, class := range errorClasses {
		if class.describes(line) {
			return "", false
		}
	}
	class, ok := classOfLine(line)
	return class.name, ok
}
