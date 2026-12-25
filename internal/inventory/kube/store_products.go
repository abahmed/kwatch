package kube

import "fmt"

// storeProduct is one database, cache or queue whose exporter, or own
// metrics page, says when it turns work away. Reading is the same for
// all: a new product is a new entry. Metric names are from the source of
// each exporter.
type storeProduct struct {
	// images are the last part of the image names that serve the page.
	images []string
	// own is true when the store itself serves it, no exporter.
	own bool
	// cluster is true when the page tells of all the store's pods.
	cluster bool
	port    string
	// states says each state the page shows, by class.
	states func(page storePage) map[StoreClass]string
	// alive is a metric the page has only while the store answers.
	alive string
}

var storeProducts = []storeProduct{
	{images: []string{"redis_exporter", "redis-exporter",
		"valkey-exporter"}, port: "9121",
		alive: "redis_connected_clients", states: redisStates},
	{images: []string{"mysqld-exporter", "mysqld_exporter"}, port: "9104",
		alive: "mysql_global_status_threads_connected", states: mysqlStates},
	{images: []string{"postgres-exporter", "postgres_exporter"},
		port: "9187", alive: "pg_settings_max_connections",
		states: postgresStates},
	{images: []string{"mongodb-exporter", "mongodb_exporter"},
		port: "9216", alive: "mongodb_ss_connections", states: mongoStates},
	{images: []string{"rabbitmq"}, own: true, port: "15692",
		alive:  "rabbitmq_alarms_memory_used_watermark",
		states: rabbitStates},
	{images: []string{"kafka-exporter", "kafka_exporter"}, cluster: true,
		port: "9308", alive: "kafka_brokers", states: kafkaStates},
}

// storePage is a metrics page.
type storePage []byte

// value is the sum of a metric's samples; -1 when it has none.
func (p storePage) value(name string) float64 {
	v, ok := sumMetric(p, name)
	if !ok {
		return -1
	}
	return v
}

// label is a label of a metric's sample.
func (p storePage) label(name, label string) string {
	out := ""
	forEachMetric(p, name, func(l map[string]string, _ float64) {
		out = l[label]
	})
	return out
}

func allConnections(limit float64) string {
	return fmt.Sprintf("takes no more connections: all %.0f are in use",
		limit)
}

func redisStates(p storePage) map[StoreClass]string {
	out := map[StoreClass]string{}
	limit := p.value("redis_max_clients")
	if limit > 0 && p.value("redis_connected_clients") >= limit {
		out[StoreFull] = allConnections(limit)
	}
	// The server refuses writes at its limit, and its use then moves
	// just around it.
	most := p.value("redis_memory_max_bytes")
	if most > 0 && p.value("redis_memory_used_bytes") >= 0.98*most &&
		p.label("redis_instance_info", "maxmemory_policy") ==
			"noeviction" {
		out[StoreNoMemory] = fmt.Sprintf("takes no more data: its memory "+
			"is at its limit (maxmemory %.0f MB) and its policy is "+
			"noeviction", most/(1<<20))
	}
	if p.value("redis_rdb_last_bgsave_status") == 0 {
		out[StoreCannotSave] =
			"takes no writes: its last save to disk failed"
	}
	if p.value("redis_master_link_up") == 0 {
		out[StoreReplicaCut] =
			"is a replica that lost its link to the primary"
	}
	if p.label("redis_instance_info", "role") == "slave" &&
		p.label("redis_slave_info", "read_only") != "0" {
		out[StoreReadOnly] = "takes no writes: it is a read-only replica"
	}
	return out
}

func mysqlStates(p storePage) map[StoreClass]string {
	out := map[StoreClass]string{}
	for _, name := range []string{"super_read_only", "read_only"} {
		if p.value("mysql_global_variables_"+name) == 1 {
			out[StoreReadOnly] = "takes no writes: " + name + " is on"
			break
		}
	}
	limit := p.value("mysql_global_variables_max_connections")
	if limit > 0 &&
		p.value("mysql_global_status_threads_connected") >= limit {
		out[StoreFull] = allConnections(limit)
	}
	return out
}

func postgresStates(p storePage) map[StoreClass]string {
	out := map[StoreClass]string{}
	switch {
	case p.value("pg_replication_is_replica") == 1:
		out[StoreReadOnly] = "takes no writes: it is a standby server"
	case p.value("pg_settings_default_transaction_read_only") == 1:
		out[StoreReadOnly] =
			"takes no writes: default_transaction_read_only is on"
	}
	// Ordinary users get none of the slots reserved for superusers.
	limit := p.value("pg_settings_max_connections") -
		max(0, p.value("pg_settings_superuser_reserved_connections"))
	used, _ := sumMetricWhere(p, "pg_stat_activity_count",
		func(l map[string]string) bool {
			return l["backend_type"] == "" ||
				l["backend_type"] == "client backend"
		})
	if limit > 0 && used >= limit {
		out[StoreFull] = allConnections(limit)
	}
	return out
}

func mongoStates(p storePage) map[StoreClass]string {
	free, found := sumMetricWhere(p, "mongodb_ss_connections",
		func(l map[string]string) bool {
			return l["conn_type"] == "available"
		})
	if !found || free > 0 {
		return nil
	}
	return map[StoreClass]string{
		StoreFull: "takes no more connections: none is left"}
}

func rabbitStates(p storePage) map[StoreClass]string {
	for _, alarm := range []struct{ metric, says string }{
		{"rabbitmq_alarms_memory_used_watermark",
			"holds publishers back: its memory alarm is on"},
		{"rabbitmq_alarms_free_disk_space_watermark",
			"holds publishers back: its free disk alarm is on"},
	} {
		if p.value(alarm.metric) >= 1 {
			return map[StoreClass]string{StoreBlocksPublish: alarm.says}
		}
	}
	return nil
}

// kafkaStates counts the partitions that miss replicas or a leader. The
// exporter leaves out the leader of a partition that has none.
func kafkaStates(p storePage) map[StoreClass]string {
	out := map[StoreClass]string{}
	if n := p.value("kafka_topic_partition_under_replicated_partition"); n > 0 {
		out[StoreFewReplicas] = fmt.Sprintf(
			"has %.0f partitions with replicas out of step", n)
	}
	led := map[string]bool{}
	forEachMetric(p, "kafka_topic_partition_leader",
		func(l map[string]string, _ float64) {
			led[l["topic"]+"/"+l["partition"]] = true
		})
	alone := 0
	forEachMetric(p, "kafka_topic_partition_replicas",
		func(l map[string]string, _ float64) {
			if !led[l["topic"]+"/"+l["partition"]] {
				alone++
			}
		})
	if alone > 0 {
		out[StoreNoLeader] = fmt.Sprintf(
			"has %d partitions without a leader", alone)
	}
	return out
}
