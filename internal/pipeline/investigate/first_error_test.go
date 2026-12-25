package investigate

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
)

func TestFirstErrorOfReadsPastAHeader(t *testing.T) {
	report := []incident.Section{{Check: incident.CheckLogs,
		Lines:   []string{"Java Network Exception:", "db query failed"},
		Matched: []int{0, 1}}}
	assert.Equal(t, "db query failed", firstErrorOf(report, signature{}))
}
