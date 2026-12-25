package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
)

func TestQueueFactReadsAsProof(t *testing.T) {
	got := evidenceSentences(caseFacts{evidence: []incident.Fact{{
		Kind: incident.FactQueue,
		Text: "Queue jobs: 5 messages ready, 0 consumers"}}})

	assert.Equal(t, []sentence{proof(weightQueue,
		"Queue jobs: 5 messages ready, 0 consumers.")}, got)
}
