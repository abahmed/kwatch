package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Operators with their own condition types are read by the table too:
// Strimzi's failure is NotReady=True, RabbitMQ's an unavailable cluster.
func TestConditionRulesCoverStrimziAndRabbitMQ(t *testing.T) {
	cases := []struct {
		name, conditionType, status string
		want                        bool
	}{
		{"strimzi not ready", "NotReady", "True", true},
		{"strimzi not not-ready", "NotReady", "False", false},
		{"rabbitmq unavailable", "ClusterAvailable", "False", true},
		{"rabbitmq available", "ClusterAvailable", "True", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want,
				ConditionFailing(tc.conditionType, tc.status))
		})
	}
}
