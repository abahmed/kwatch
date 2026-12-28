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
		got.Sentence(recNow))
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
		got.Sentence(recNow))
}

func TestRecurrenceLastFixNeedsAnObservedChange(t *testing.T) {
	fixed := toldAgo(2, detection.ModeCrashLoop)
	fixed.Fix, fixed.FixWhat, fixed.FixBy =
		FixRollback, "rollback to revision 13", "alice"
	plain := toldAgo(1, detection.ModeCrashLoop)
	plain.Fix = FixNone
	withFix := recIncident(toldAgo(5, detection.ModeCrashLoop), fixed)

	assert.Equal(t, "Seen 2 times in the last 30 days. Last recovered "+
		"after a rollback to revision 13 by alice (2d ago).",
		withFix.RecurrenceAt(recNow).Sentence(recNow))
	// The latest occurrence has no observed fix: no claim, even though
	// an earlier one had.
	assert.Equal(t, "Seen 2 times in the last 30 days.",
		recIncident(fixed, plain).RecurrenceAt(recNow).Sentence(
			recNow))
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

// Every form fixedWhat can store reads right after "Last recovered after".
func TestRecurrenceWordsEveryKindOfFix(t *testing.T) {
	deploy := entity(kube.KindDeployment, "api")
	secret := entity(kube.KindSecret, "db-creds")
	config := entity(kube.KindConfigMap, "flags")
	after := func(c inventory.Change) *Incident {
		return &Incident{Fix: FixChange, FixedBy: &c, Recovery: Recovery{
			After: &RecoveredAfter{What: changeWords(c)}}}
	}
	for want, p := range map[string]*Incident{
		"the deploy of commit 952c55b to api": after(inventory.Change{
			Entity: deploy, Commit: "952c55b"}),
		"the creation of Secret db-creds": after(inventory.Change{
			Entity: secret, Created: true}),
		"the deletion of ConfigMap flags": after(inventory.Change{
			Entity: config, Deleted: true}),
		"a config fix": {Fix: FixConfig,
			FixedBy: &inventory.Change{Entity: config}},
		"a change": {Fix: FixChange,
			FixedBy: &inventory.Change{Entity: deploy}},
		"a rollback": {Fix: FixRollback,
			FixedBy: &inventory.Change{Entity: deploy}},
		"a rollback to revision 13": {Fix: FixRollback,
			FixedBy: &inventory.Change{Entity: deploy, Revision: "13"}},
		"its node was replaced": {Fix: FixNodeReplaced,
			FixedBy: &inventory.Change{Entity: deploy}},
	} {
		what, _ := fixedWhat(p)
		assert.Equal(t, want, withArticle(what))
	}
}

func TestMomentWordsNameAnotherDay(t *testing.T) {
	now := time.Date(2026, 12, 13, 0, 10, 0, 0, time.UTC)
	assert.Equal(t, "at 00:05 UTC", MomentWords(now, now.Add(-5*time.Minute)))
	assert.Equal(t, "on 12 Dec at 23:55 UTC",
		MomentWords(now, now.Add(-15*time.Minute)))
}
