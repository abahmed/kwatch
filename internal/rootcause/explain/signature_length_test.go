package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// A long exception class name takes most of the first 80 characters:
// the host refused, or the reason, comes after them, and different
// errors must stay different signatures.
func TestLongSignaturesKeepWhatFollowsTheClassName(t *testing.T) {
	const netty = "io.netty.channel.AbstractChannel$" +
		"AnnotatedConnectException: Connection refused: "
	const pool = "com.zaxxer.hikari.pool.HikariPool$" +
		"PoolInitializationException: Failed to initialize pool: "
	for _, pair := range [][2]string{
		{netty + "redis.prod.example.com/52.1.1.1:6379",
			netty + "kafka.prod.example.com/52.2.2.2:9092"},
		{pool + "Connection to db:5432 refused.",
			pool + "FATAL: password authentication failed for user " +
				"\"app\""},
	} {
		a, b := normalizeSignature(pair[0]), normalizeSignature(pair[1])
		if a == "" || a == b {
			t.Errorf("one signature %q for\n %q\n %q", a, pair[0],
				pair[1])
		}
	}
}

// Three unrelated Java workloads, each refused by a different outside
// service, are not one shared error.
func TestLongSignaturesDoNotJoinDifferentHosts(t *testing.T) {
	const netty = "io.netty.channel.AbstractChannel$" +
		"AnnotatedConnectException: Connection refused: "
	hosts := map[string]string{
		"orders": "redis.prod.example.com/52.1.1.1:6379",
		"etl":    "kafka.prod.example.com/52.2.2.2:9092",
		"search": "es.prod.example.com/52.3.3.3:9200",
	}
	f := newFixture(t)
	var effects []inventory.EntityID
	for name, host := range hosts {
		for _, pod := range f.workload("ns-"+name, name, 2) {
			c := containerOf(pod)
			f.failError(c, detection.ModeCrashLoop, netty+host)
			effects = append(effects, c)
		}
	}
	e := f.explain()
	for _, id := range effects {
		if c, ok := e.CauseOf(id); ok &&
			c.Root.Kind == KindFailureSignature {
			t.Errorf("%s blamed on the shared error %q", id, c.Root.Name)
		}
	}
}
