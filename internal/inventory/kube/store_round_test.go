package kube

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

func TestStoreStatesFromPages(t *testing.T) {
	for name, c := range map[string]struct {
		states func(storePage) map[StoreClass]string
		page   string
		want   []StoreClass
	}{
		"redis at its limit": {redisStates,
			"redis_connected_clients 10\nredis_max_clients 10\n" +
				"redis_memory_used_bytes 1.04e+08\n" +
				"redis_memory_max_bytes 1.048576e+08\n" +
				"redis_rdb_last_bgsave_status 0\n" +
				`redis_instance_info{maxmemory_policy="noeviction",` +
				`role="master"} 1`,
			[]StoreClass{StoreFull, StoreNoMemory, StoreCannotSave}},
		"redis that evicts": {redisStates,
			"redis_connected_clients 9\nredis_max_clients 10\n" +
				"redis_memory_used_bytes 1.048576e+08\n" +
				"redis_memory_max_bytes 1.048576e+08\n" +
				"redis_rdb_last_bgsave_status 1\n" +
				`redis_instance_info{maxmemory_policy="allkeys-lru",` +
				`role="master"} 1`, nil},
		"redis without a limit": {redisStates,
			"redis_memory_used_bytes 1e+09\nredis_memory_max_bytes 0", nil},
		"cut redis replica": {redisStates,
			`redis_instance_info{role="slave"} 1` + "\n" +
				`redis_slave_info{read_only="1"} 1` + "\n" +
				`redis_master_link_up{master_host="m"} 0`,
			[]StoreClass{StoreReplicaCut, StoreReadOnly}},
		"mysql": {mysqlStates, "mysql_global_variables_read_only 1\n" +
			"mysql_global_variables_max_connections 151\n" +
			"mysql_global_status_threads_connected 151",
			[]StoreClass{StoreReadOnly, StoreFull}},
		"healthy mysql": {mysqlStates, "mysql_global_variables_read_only 0" +
			"\nmysql_global_variables_max_connections 151\n" +
			"mysql_global_status_threads_connected 150", nil},
		"postgres without ordinary slots": {postgresStates,
			"pg_settings_max_connections 20\n" +
				"pg_settings_superuser_reserved_connections 3\n" +
				`pg_stat_activity_count{backend_type="client backend"} 17`,
			[]StoreClass{StoreFull}},
		"postgres whose workers fill the count": {postgresStates,
			"pg_settings_max_connections 20\n" +
				`pg_stat_activity_count{backend_type="client backend"} 9` +
				"\n" + `pg_stat_activity_count{backend_type="walsender"} 20`,
			nil},
		"postgres standby": {postgresStates, "pg_replication_is_replica 1",
			[]StoreClass{StoreReadOnly}},
		"mongo": {mongoStates,
			`mongodb_ss_connections{conn_type="available"} 0` + "\n" +
				`mongodb_ss_connections{conn_type="current"} 100`,
			[]StoreClass{StoreFull}},
		"rabbit": {rabbitStates, "rabbitmq_alarms_memory_used_watermark 0\n" +
			"rabbitmq_alarms_free_disk_space_watermark 1",
			[]StoreClass{StoreBlocksPublish}},
		"kafka": {kafkaStates,
			`kafka_topic_partition_replicas{topic="a",partition="0"} 3` +
				"\n" + `kafka_topic_partition_replicas{topic="a",` +
				`partition="1"} 3` + "\n" +
				`kafka_topic_partition_leader{topic="a",partition="0"} 1` +
				"\nkafka_topic_partition_under_replicated_partition 1",
			[]StoreClass{StoreFewReplicas, StoreNoLeader}},
	} {
		var got []StoreClass
		for class := range c.states(storePage(c.page)) {
			got = append(got, class)
		}
		assert.ElementsMatch(t, c.want, got, name)
	}
}

type onePage struct{ body string }

func (p *onePage) Read(
	context.Context, string, string, string, string,
) ([]byte, bool) {
	return []byte(p.body), p.body != ""
}

func TestStoreRoundRecordsWhenAStateBeganAndEnded(t *testing.T) {
	model := inventory.NewModel(inventory.Options{})
	pod := inventory.CoreID(KindPod, "shop", "db-0")
	for name, image := range map[string]string{
		"db": "mysql:8", "metrics": "prom/mysqld-exporter:v0.15@sha256:ab",
	} {
		model.Apply(inventory.Observation{Kind: inventory.Observed,
			At:     trafficStart,
			Entity: inventory.CoreID(KindContainer, "shop", "db-0/"+name),
			Attributes: map[string]inventory.Value{
				AttrImage: inventory.Text(image)}})
	}
	model.Apply(inventory.Observation{Kind: inventory.Observed,
		At: trafficStart, Entity: pod})
	const answers = "mysql_global_status_threads_connected 1\n"
	page, now := &onePage{}, trafficStart
	var sent []inventory.Observation
	round := NewStoreRound(TrafficRoundConfig{Model: model, Pages: page,
		Now: func() time.Time { return now },
		Submit: func(_ context.Context, o ...inventory.Observation) {
			sent = append(sent, o...)
			for _, one := range o {
				model.Apply(one)
			}
		}})
	read := func(body string) []StoreState {
		page.body = body
		round.Round(context.Background())
		now = now.Add(time.Minute)
		return StoreStates(model.Notes(pod, time.Time{}))
	}

	assert.Empty(t, read(answers+"mysql_global_variables_read_only 0"))
	states := read(answers + "mysql_global_variables_read_only 1")
	require.Len(t, states, 1)
	assert.Equal(t, StoreState{Class: StoreReadOnly,
		Says: "takes no writes: read_only is on", Clear: trafficStart},
		states[0])
	read(answers + "mysql_global_variables_read_only 1")
	assert.Len(t, sent, 1, "a state that stands is not repeated at once")
	assert.Len(t, read(""), 1, "no answer says nothing")
	assert.Empty(t, read(answers+"mysql_global_variables_read_only 0"))
}

func TestStoreTargetsNeedOneStoreBehindALoneExporter(t *testing.T) {
	model := inventory.NewModel(inventory.Options{})
	model.Apply(inventory.Observation{Kind: inventory.Observed,
		At:     trafficStart,
		Entity: inventory.CoreID(KindContainer, "mon", "exp/e"),
		Attributes: map[string]inventory.Value{
			AttrImage: inventory.Text("oliver006/redis_exporter")}})

	assert.Empty(t, storeTargets(model))
}

func TestAnExporterNamesItsStoreInItsArguments(t *testing.T) {
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "mq"},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{
			Image: "danielqsj/kafka-exporter:v1.8",
			Args:  []string{"--kafka.server=kafka:9092"}}}}}

	assert.Equal(t, "mq/kafka:9092", serviceCallsText(podServiceCalls(pod)))
	pod.Spec.Containers[0].Image = "registry.example.com/app:1"
	assert.Empty(t, podServiceCalls(pod), "an app's words stay unread")
}
