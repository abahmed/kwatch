package scenarios

import (
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// storeCase is a store that says something of itself in its own
// numbers, and callers that fail with words of their own.
type storeCase struct {
	name, description string
	class             kube.StoreClass
	says, callerSays  string
	// late: the store got there only after the callers began to fail.
	late bool
	// away: the callers are configured to call another Service.
	away bool
	// fine: no caller fails.
	fine bool
}

const (
	mysqlReadOnly = "ERROR 1290 (HY000): The MySQL server is running " +
		"with the --read-only option so it cannot execute this statement"
	pgFull  = "FATAL: sorry, too many clients already"
	redisNo = "OOM command not allowed when used memory > 'maxmemory'."
)

// storeStateScenarios: one per state, each next to its look-alikes.
func storeStateScenarios() []scenario {
	cases := []storeCase{
		{name: "store-read-only-callers-crash",
			description: "MySQL is read-only by its own numbers and its " +
				"callers crash with the refusal; its probe passes.",
			class: kube.StoreReadOnly, callerSays: mysqlReadOnly,
			says: "takes no writes: read_only is on"},
		{name: "store-connections-full-callers-crash",
			description: "PostgreSQL has no connection left by its own " +
				"numbers and its callers crash with the refusal.",
			class: kube.StoreFull, callerSays: pgFull,
			says: "takes no more connections: all 97 are in use"},
		{name: "store-memory-full-callers-crash",
			description: "Redis is at maxmemory with noeviction and its " +
				"callers crash with the refusal.",
			class: kube.StoreNoMemory, callerSays: redisNo,
			says: "takes no more data: its memory is at its limit " +
				"(maxmemory 100 MB) and its policy is noeviction"},
		{name: "store-cannot-save-callers-crash",
			description: "Redis failed to save to disk and refuses writes; " +
				"its callers crash with the refusal.",
			class: kube.StoreCannotSave,
			callerSays: "MISCONF Redis is configured to save RDB " +
				"snapshots, but it's currently unable to persist to disk.",
			says: "takes no writes: its last save to disk failed"},
		{name: "store-replica-cut-callers-crash",
			description: "A Redis replica lost its primary and answers no " +
				"reads; its callers crash with the refusal.",
			class: kube.StoreReplicaCut,
			callerSays: "MASTERDOWN Link with MASTER is down and " +
				"replica-serve-stale-data is set to 'no'.",
			says: "is a replica that lost its link to the primary"},
		{name: "queue-blocks-publishers-callers-crash",
			description: "RabbitMQ holds publishers back on its memory " +
				"alarm; its callers crash with the reason it gave.",
			class:      kube.StoreBlocksPublish,
			callerSays: "Error: connection.blocked: low on memory",
			says:       "holds publishers back: its memory alarm is on"},
		{name: "queue-replicas-short-callers-crash",
			description: "Kafka has replicas out of step by its own " +
				"numbers; its callers crash with the refusal.",
			class: kube.StoreFewReplicas,
			callerSays: "org.apache.kafka.common.errors." +
				"NotEnoughReplicasException: Messages are rejected since " +
				"there are fewer in-sync replicas than required.",
			says: "has 4 partitions with replicas out of step"},
		{name: "store-read-only-replica-healthy", fine: true,
			description: "A read-only replica serves reads; nothing fails.",
			class:       kube.StoreReadOnly,
			says:        "takes no writes: it is a read-only replica"},
		{name: "queue-alarm-nobody-fails", fine: true,
			description: "RabbitMQ's disk alarm is on and no caller fails.",
			class:       kube.StoreBlocksPublish,
			says:        "holds publishers back: its free disk alarm is on"},
		{name: "store-read-only-callers-fail-otherwise",
			description: "The store is a read-only replica; its callers " +
				"crash for a reason of their own.",
			class: kube.StoreReadOnly,
			callerSays: "panic: invalid value for PORT: " +
				"strconv.Atoi: parsing \"abc\": invalid syntax",
			says: "takes no writes: it is a read-only replica"},
		{name: "store-full-after-callers-failed", late: true,
			description: "The callers failed on a refusal well before the " +
				"store ran out of connections.",
			class: kube.StoreFull, callerSays: pgFull,
			says: "takes no more connections: all 97 are in use"},
		{name: "store-full-is-not-the-one-called", away: true,
			description: "The callers name another database's Service; the " +
				"full one is not theirs.",
			class: kube.StoreFull, callerSays: pgFull,
			says: "takes no more connections: all 97 are in use"},
	}
	out := make([]scenario, 0, len(cases))
	for _, one := range cases {
		out = append(out, one.scenario())
	}
	return out
}

func (s storeCase) scenario() scenario {
	const store = "statefulset/shop/orders-db"
	e := expectation{Name: s.name, Description: s.description,
		Root: store, Tier: "notify", MaxMessages: 3,
		MustNotBlame: []string{"node//n1", "node//n2"},
		Tail:         duration(10 * time.Minute)}
	switch {
	case s.fine:
		e.Quiet, e.Root, e.Tier, e.MaxMessages = true, "", "", 0
	case s.late || s.away || s.class == kube.StoreReadOnly &&
		s.callerSays != mysqlReadOnly:
		e.Root = "deployment/shop/api"
		e.MustNotBlame = append(e.MustNotBlame, store)
	}
	return scenario{expect: e, build: s.build}
}

func (s storeCase) build(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-b"))
	store := g10Sts(c, "shop", "orders-db", []string{"n1"}, nil)
	db := operatorBroker(c, store, 0, "n1")
	c.list(clusterService(c, "shop", "orders-db", 5432),
		trafficSlice(c, "orders-db", db))
	calls := "orders-db"
	if s.away {
		calls = "users-db"
		c.list(clusterService(c, "shop", calls, 5432))
		other := g10Sts(c, "shop", calls, []string{"n1"}, nil)
		c.list(trafficSlice(c, calls, operatorBroker(c, other, 0, "n1")))
	}
	api := c.deployment("shop", "api", "registry.example.com/api:4", 2)
	configTemplate(api, func(spec *corev1.PodSpec) {
		spec.Containers[0].Env = []corev1.EnvVar{{Name: "DB_ADDR",
			Value: fmt.Sprintf("%s:5432", c.n(calls))}}
	})
	c.list(api.objects())
	c.list(api.pod(0, "n2"), api.pod(1, "n2"))
	c.after(10 * time.Minute)
	pod := inventory.CoreID(kube.KindPod, db.Namespace, db.Name)
	state := func(clear time.Time) {
		c.emit(kube.StoreStateNote(pod, kube.StoreState{Class: s.class,
			Says: s.says, Clear: clear}, c.now))
	}
	if !s.late {
		state(c.now.Add(-time.Minute))
	}
	c.after(30 * time.Second)
	for restarts := int32(1); restarts <= 5; restarts++ {
		if !s.fine {
			c.update(api.pod(0, "n2", crashLoop(1, "Error",
				s.callerSays, restarts)))
			c.update(api.pod(1, "n2", crashLoop(1, "Error",
				s.callerSays, restarts)))
			api.setReady(0)
			c.update(api.objects())
		}
		c.after(time.Minute)
		if s.late && restarts == 3 {
			state(c.now.Add(-time.Minute))
		}
	}
}
