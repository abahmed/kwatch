package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var recNow = at(0)

func toldAgo(daysAgo int, mode detection.Mode) Occurrence {
	resolved := recNow.Add(-time.Duration(daysAgo) * 24 * time.Hour)
	return Occurrence{Heard: true, Mode: mode,
		Opened: resolved.Add(-time.Hour), Resolved: resolved}
}

func recIncident(h ...Occurrence) Incident {
	return Incident{Mode: detection.ModeCrashLoop, History: h,
		Opened: recNow.Add(-time.Minute)}
}

func TestRecurrenceCountsToldOccurrencesInWindow(t *testing.T) {
	blip := toldAgo(3, detection.ModeCrashLoop)
	blip.Heard = false
	p := recIncident(toldAgo(40, detection.ModeCrashLoop),
		toldAgo(10, detection.ModeCrashLoop), blip,
		toldAgo(5, detection.ModeOOMKilled), toldAgo(4, detection.ModeCrashLoop))

	got := p.RecurrenceAt(recNow)

	assert.Equal(t, 2, got.Count)
	assert.Equal(t, "Seen 2 times in the last 30 days.",
		got.Sentence(recNow, true))
}

func TestRecurrenceAbsentForFirstTimeAndInsideRepeatRun(t *testing.T) {
	assert.Zero(t, recIncident().RecurrenceAt(recNow).Count)
	p := recIncident(toldAgo(10, detection.ModeCrashLoop))
	p.RepeatCount = 2
	assert.Zero(t, p.RecurrenceAt(recNow).Count)
	soon := toldAgo(0, detection.ModeCrashLoop)
	soon.Resolved = recNow.Add(-30 * time.Minute)
	soon.Opened = soon.Resolved.Add(-10 * time.Minute)
	p = recIncident(toldAgo(10, detection.ModeCrashLoop), soon)
	assert.Zero(t, p.RecurrenceAt(recNow).Count)
}

func TestRecurrenceSingularWording(t *testing.T) {
	got := recIncident(toldAgo(2, detection.ModeCrashLoop)).RecurrenceAt(recNow)
	assert.Equal(t, "Seen once in the last 30 days.",
		got.Sentence(recNow, true))
}

func TestRecurrenceLastFixNeedsAnObservedChange(t *testing.T) {
	fixed := toldAgo(2, detection.ModeCrashLoop)
	fixed.Fix, fixed.FixWhat, fixed.FixBy =
		FixRollback, "rollback to revision 13", "alice"
	plain := toldAgo(1, detection.ModeCrashLoop)
	plain.Fix = FixNone
	withFix := recIncident(toldAgo(5, detection.ModeCrashLoop), fixed)

	assert.Equal(t, "Seen 2 times in the last 30 days. Last fixed by "+
		"alice, rollback to revision 13 (2d ago).",
		withFix.RecurrenceAt(recNow).Sentence(recNow, true))
	assert.Equal(t, "Seen 2 times in the last 30 days.",
		withFix.RecurrenceAt(recNow).Sentence(recNow, false))
	// The latest occurrence has no observed fix: no claim, even though
	// an earlier one had.
	assert.Equal(t, "Seen 2 times in the last 30 days.",
		recIncident(fixed, plain).RecurrenceAt(recNow).Sentence(
			recNow, true))
}

func TestFixedWhatClaimsOnlyObservedChanges(t *testing.T) {
	p := &Incident{Fix: FixRollback}
	what, _ := fixedWhat(p)
	assert.Empty(t, what, "no observed change, no claim")
	p.FixedBy = &inventory.Change{Actor: "alice", Revision: "13"}
	what, by := fixedWhat(p)
	assert.Equal(t, "rollback to revision 13", what)
	assert.Equal(t, "alice", by)
	p.Fix = FixNone
	what, _ = fixedWhat(p)
	assert.Empty(t, what)
}

func TestFingerprintFollowsRootTriggerAndMode(t *testing.T) {
	a := inventory.CoreID(kube.KindDeployment, "shop", "api")
	node := inventory.CoreID(kube.KindNode, "", "api")
	base := FingerprintOf(a, TriggerRollout, detection.ModeCrashLoop)
	assert.Equal(t, base, FingerprintOf(a, TriggerRollout,
		detection.ModeCrashLoop))
	assert.NotEqual(t, base, FingerprintOf(a, TriggerRollout,
		detection.ModeOOMKilled))
	assert.NotEqual(t, base, FingerprintOf(node, TriggerRollout,
		detection.ModeCrashLoop))
}

func recRecord(n int, resolved time.Time) Record {
	r := Record{ID: "inc"}
	for i := 0; i < n; i++ {
		r.History = append(r.History, Occurrence{Heard: true,
			Resolved: resolved.Add(time.Duration(i) * time.Second)})
	}
	return r
}

func TestTrimHistoryDropsOldAndCapsOldestFirst(t *testing.T) {
	old := recNow.Add(-31 * 24 * time.Hour)
	out := TrimHistory([]Record{recRecord(5, old)}, recNow)
	require.Empty(t, out[0].History)

	recent := recNow.Add(-time.Hour)
	many := TrimHistory([]Record{recRecord(30, recent),
		recRecord(30, recent.Add(time.Minute))}, recNow)
	total := len(many[0].History) + len(many[1].History)
	assert.Equal(t, 60, total, "under the cap nothing is dropped")

	var records []Record
	for i := 0; i < 40; i++ {
		records = append(records, recRecord(30,
			recent.Add(time.Duration(i)*time.Minute)))
	}
	records = TrimHistory(records, recNow)
	total = 0
	for _, r := range records {
		total += len(r.History)
	}
	assert.Equal(t, MaxOccurrences, total)
	assert.Empty(t, records[0].History, "the oldest are evicted first")
	assert.Len(t, records[39].History, 30)
}

func TestStateStaysUnderTheCapAfterTenThousandResolves(t *testing.T) {
	var history []Occurrence
	for i := 0; i < 10000; i++ {
		history = appendHistory(history, Occurrence{Heard: true,
			Resolved: recNow.Add(-time.Duration(i) * time.Second)})
	}
	require.LessOrEqual(t, len(history), HistoryKept)
	records := make([]Record, 0, 100)
	for i := 0; i < 100; i++ {
		records = append(records, Record{History: history})
	}
	total := 0
	for _, r := range TrimHistory(records, recNow) {
		total += len(r.History)
	}
	assert.LessOrEqual(t, total, MaxOccurrences)
}

func TestOlderRecordsWithoutNewFieldsStillCount(t *testing.T) {
	o := toldAgo(3, detection.ModeCrashLoop)
	require.Empty(t, o.Fingerprint)
	got := recIncident(o).RecurrenceAt(recNow)
	assert.Equal(t, 1, got.Count)
	assert.Nil(t, got.LastFix)
}
