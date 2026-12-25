package investigate

import "github.com/abahmed/kwatch/internal/inventory/kube"

// A queueSource is where one product writes the queue numbers: its
// metric names and labels. Reading them is the same for all. The names
// are those of danielqsj/kafka_exporter (also the Kafka Exporter of
// Strimzi), LinkedIn Burrow's /metrics, and the RabbitMQ Prometheus
// plugin, whose per-queue series come from /metrics/per-object or, with
// the rabbitmq_detailed_ prefix, /metrics/detailed.
type queueSource struct {
	// role is the kind of name the source is asked by.
	role, label string
	// waiting, unacked and consumers are series selectors; unacked and
	// consumers may be empty.
	waiting, unacked, consumers string
	// per are the labels that tell one result apart, and summed, when
	// set, the labels of the parts added into it (a topic's
	// partitions).
	per, summed string
}

var queueSources = []queueSource{
	{role: kube.QueueRoleGroup, label: "consumergroup",
		waiting:   "kafka_consumergroup_lag",
		consumers: "kafka_consumergroup_members",
		per:       "consumergroup, topic", summed: "partition"},
	{role: kube.QueueRoleTopic, label: "topic",
		waiting: "kafka_consumergroup_lag",
		per:     "consumergroup, topic", summed: "partition"},
	{role: kube.QueueRoleGroup, label: "consumer_group",
		waiting: "burrow_kafka_consumer_partition_lag",
		per:     "consumer_group, topic", summed: "partition"},
	{role: kube.QueueRoleTopic, label: "topic",
		waiting: "burrow_kafka_consumer_partition_lag",
		per:     "consumer_group, topic", summed: "partition"},
	{role: kube.QueueRoleQueue, label: "queue",
		waiting:   `{__name__=~"rabbitmq(_detailed)?_queue_messages_ready"`,
		unacked:   `{__name__=~"rabbitmq(_detailed)?_queue_messages_unacked"`,
		consumers: `{__name__=~"rabbitmq(_detailed)?_queue_consumers"`,
		per:       "queue, vhost"},
}

// selector narrows a metric to the name. A metric already holding a
// selector ("{__name__=~...") is closed after the label.
func (q queueSource) selector(metric, name string) string {
	match := q.label + "=" + quoteLabel(name) + "}"
	if metric[0] == '{' {
		return metric + "," + match
	}
	return metric + "{" + match
}

// query is the PromQL of one number. Series of the same partition or
// queue scraped twice are taken once, then the partitions are added.
func (q queueSource) query(metric, name string) string {
	per := q.per
	if q.summed != "" {
		per += ", " + q.summed
	}
	// The exporter writes -1 for an offset it could not read.
	once := "max by (" + per + ")(" + q.selector(metric, name) + " >= 0)"
	if q.summed == "" {
		return once
	}
	return "sum by (" + q.per + ")(" + once + ")"
}
