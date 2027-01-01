package kube

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
)

func oomEntity(t *testing.T, reason string) inventory.Entity {
	t.Helper()
	id := inventory.CoreID(KindContainer, "shop", "api-1/app")
	model := inventory.NewModel(inventory.Options{})
	_, err := model.Apply(inventory.Observation{
		Kind: inventory.Observed, Source: "test", At: time.Unix(1000, 0).UTC(),
		Entity: id, Attributes: map[string]inventory.Value{
			AttrLastReason: inventory.Text(reason)}})
	assert.NoError(t, err)
	e, _ := model.Entity(id)
	return e
}

func TestMemoryKillQuotesNoWarning(t *testing.T) {
	lines := []string{"[08:07:00 INF ] started",
		"[08:07:41 WRN] Failed to determine the https port"}
	e := oomEntity(t, "OOMKilled")
	assert.Empty(t, FirstErrorLine(QuotableLines(e, lines)))
	assert.Empty(t, QuotableExcerpt(e, lines))
	assert.Empty(t, QuotableText(e, lines[1]))

	withError := append(lines, "[08:07:50 ERR] out of buffers")
	assert.Equal(t, withError[2:], QuotableExcerpt(e, withError))
	assert.Equal(t, withError[2],
		FirstErrorLine(QuotableLines(e, withError)))
}

// A start-up crash keeps its warning fallback.
func TestOtherCrashKeepsTheWarning(t *testing.T) {
	lines := []string{"[08:07:41 WRN] Failed to bind the port"}
	e := oomEntity(t, "Error")
	assert.Equal(t, lines[0], FirstErrorLine(QuotableLines(e, lines)))
	assert.Equal(t, lines, QuotableExcerpt(e, lines))
}
