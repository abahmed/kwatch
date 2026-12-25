package kube

import (
	"regexp"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Queue names are what ties a workload to a queue: the consumer group,
// queue or topic its configuration writes. They are identifiers, not
// credentials; only a plain word under a name that says it is one of
// the three is kept, at most maxQueueNames of them.

// AttrQueueNames lists "role=name" entries, space-separated, on a
// workload (from its template) and on a KEDA object (from its
// triggers).
const AttrQueueNames = "queue.names"

// The roles of a queue name.
const (
	QueueRoleGroup = "group"
	QueueRoleQueue = "queue"
	QueueRoleTopic = "topic"
)

// QueueName is one name and what it names.
type QueueName struct{ Role, Name string }

// maxQueueNames bounds the names kept for one object.
const maxQueueNames = 8

// plainQueueName is the shape a queue, topic or group name may have.
var plainQueueName = regexp.MustCompile(
	`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// notQueueWords are the words that make a variable or flag about a
// queue setting rather than its name: QUEUE_URL, TOPIC_PREFIX.
var notQueueWords = []string{
	"URL", "HOST", "PORT", "SIZE", "LIMIT", "MAX", "MIN", "COUNT",
	"TIMEOUT", "TYPE", "DRIVER", "ENABLED", "MODE", "CONCURRENCY",
	"WORKERS", "PREFIX", "SUFFIX", "BACKEND", "ADDR", "ADDRESS", "DIR",
	"PATH", "CLASS", "CONNECTION", "PROVIDER", "PARTITIONS", "DEPTH",
}

// queueRole is what the variable or flag name says its value names:
// KAFKA_GROUP_ID a group, ORDERS_QUEUE a queue, --topic a topic.
func queueRole(name string) string {
	if secretNamed(name) {
		return ""
	}
	words := nameTokens(name)
	for _, w := range words {
		if slices.Contains(notQueueWords, w) {
			return ""
		}
	}
	has := func(w ...string) bool {
		return slices.ContainsFunc(words, func(x string) bool {
			return slices.Contains(w, x)
		})
	}
	switch {
	case has("GROUP", "GROUPID") && (has("KAFKA", "CONSUMER") ||
		slices.Equal(words, []string{"GROUP", "ID"})):
		return QueueRoleGroup
	case has("QUEUE", "QUEUES", "QUEUENAME"):
		return QueueRoleQueue
	case has("TOPIC", "TOPICS"):
		return QueueRoleTopic
	}
	return ""
}

// queueNamesOf are the names value holds for role; a comma list holds
// several.
func queueNamesOf(role, value string) []QueueName {
	var out []QueueName
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if role == "" || !plainQueueName.MatchString(part) ||
			strings.Trim(part, "0123456789") == "" ||
			part == "true" || part == "false" {
			continue
		}
		out = append(out, QueueName{Role: role, Name: part})
	}
	return out
}

// templateQueueNames reads the names a template's plain environment
// values and flags write.
func templateQueueNames(spec corev1.PodSpec) []QueueName {
	var out []QueueName
	containers := append(append([]corev1.Container(nil),
		spec.InitContainers...), spec.Containers...)
	for _, c := range containers {
		for _, env := range c.Env {
			if env.ValueFrom == nil {
				out = append(out,
					queueNamesOf(queueRole(env.Name), env.Value)...)
			}
		}
		out = append(out, flagQueueNames(
			append(append([]string(nil), c.Command...), c.Args...))...)
	}
	return out
}

// flagQueueNames reads "--topic=x" and "--topic x".
func flagQueueNames(words []string) []QueueName {
	var out []QueueName
	for i, word := range words {
		if !isFlag(word) {
			continue
		}
		flag, value, attached := strings.Cut(word, "=")
		if !attached && i+1 < len(words) && !isFlag(words[i+1]) {
			value = words[i+1]
		}
		out = append(out, queueNamesOf(queueRole(flag), value)...)
	}
	return out
}

// setQueueNames sets AttrQueueNames from names, once each, bounded.
func setQueueNames(attrs map[string]inventory.Value, names []QueueName) {
	var parts []string
	for _, n := range names {
		text := n.Role + "=" + n.Name
		if !slices.Contains(parts, text) && len(parts) < maxQueueNames {
			parts = append(parts, text)
		}
	}
	if len(parts) > 0 {
		attrs[AttrQueueNames] = inventory.Text(strings.Join(parts, " "))
	}
}

// ParseQueueNames reads AttrQueueNames back.
func ParseQueueNames(text string) []QueueName {
	var out []QueueName
	for _, part := range strings.Fields(text) {
		if role, name, ok := strings.Cut(part, "="); ok {
			out = append(out, QueueName{Role: role, Name: name})
		}
	}
	return out
}

// errorQueue finds a queue, topic or group an error line names: after
// the word, quoted, or with a separator in it (so "queue is full" names
// nothing).
var errorQueue = regexp.MustCompile(`(?i)\b(queue|topic|consumer ` +
	`group|group[ ._-]?id)\b\s*[:=]?\s*(?:['"` + "`" + `]` +
	`([A-Za-z0-9][A-Za-z0-9._-]{0,127})['"` + "`" + `]|` +
	`([A-Za-z0-9]+[._-][A-Za-z0-9._-]*[A-Za-z0-9]))`)

// QueueNamesIn are the names an error text writes.
func QueueNamesIn(text string) []QueueName {
	var out []QueueName
	for _, m := range errorQueue.FindAllStringSubmatch(text, maxQueueNames) {
		role := QueueRoleGroup
		if word := strings.ToLower(m[1]); word == QueueRoleQueue ||
			word == QueueRoleTopic {
			role = word
		}
		out = append(out, queueNamesOf(role, m[2]+m[3])...)
	}
	return out
}
