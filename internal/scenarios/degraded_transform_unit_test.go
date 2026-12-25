package scenarios

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/replay"
)

var degradedPod = entityID("pod", "shop", "api-0")

func noteAt(at time.Time, reason, msg string) replay.Entry {
	return replay.Entry{At: at, Observation: inventory.Observation{
		Kind: inventory.Noted, Source: informerSource, At: at,
		Entity: degradedPod, Note: inventory.Note{At: at,
			Source: "kubelet", Reason: reason, Message: msg, Count: 1,
			Warning: true}}}
}

func stateAt(
	at time.Time, kind inventory.ObservationKind, id inventory.EntityID,
	status string,
) replay.Entry {
	obs := inventory.Observation{Kind: kind, Source: informerSource,
		At: at, Entity: id}
	if status != "" {
		obs.Attributes = map[string]inventory.Value{
			"phase": inventory.Text(status)}
	}
	return replay.Entry{At: at, Observation: obs}
}

func messagesOf(entries []replay.Entry) []string {
	var out []string
	for _, en := range entries {
		if isNote(en) {
			out = append(out, en.Observation.Note.Message)
		}
	}
	return out
}

func TestAggregateCombinesTheTenthDistinctMessage(t *testing.T) {
	t.Parallel()
	var entries []replay.Entry
	for i := range 12 {
		entries = append(entries, noteAt(judgeAt(0).Add(
			time.Duration(i)*time.Second), "Failed", fmt.Sprint("m", i)))
	}
	ed := aggregate(entries, false)
	got := messagesOf(ed.entries)
	if ed.changed != 3 || got[8] != "m8" ||
		got[9] != combinedPrefix+"m9" || got[11] != combinedPrefix+"m11" {
		t.Errorf("changed %d, messages %v: want m9..m11 combined",
			ed.changed, got)
	}
	if entries[9].Observation.Note.Message != "m9" {
		t.Error("the input log was edited")
	}
}

func TestAggregateForgetsMessagesOlderThanTheWindow(t *testing.T) {
	t.Parallel()
	var entries []replay.Entry
	for i := range 12 {
		entries = append(entries, noteAt(judgeAt(i*11), "Failed",
			fmt.Sprint("m", i)))
	}
	if ed := aggregate(entries, false); ed.changed != 0 {
		t.Errorf("changed %d: messages 11 minutes apart never combine",
			ed.changed)
	}
	ed := aggregate(entries[:2], true)
	if ed.changed != 2 || !strings.HasPrefix(
		messagesOf(ed.entries)[0], combinedPrefix) {
		t.Errorf("saturated: changed %d, want every message combined",
			ed.changed)
	}
}

func TestSpamFilterKeepsABurstThenOnePerRefill(t *testing.T) {
	t.Parallel()
	var entries []replay.Entry
	for i := range 30 {
		entries = append(entries, noteAt(judgeAt(0).Add(
			time.Duration(i)*time.Second), "BackOff", fmt.Sprint("m", i)))
	}
	later := judgeAt(5).Add(time.Second)
	entries = append(entries, noteAt(later, "BackOff", "late"))
	ed := spamFilter(entries, spamBurst)
	got := messagesOf(ed.entries)
	if ed.changed != 5 || len(got) != 26 || got[25] != "late" {
		t.Errorf("dropped %d, kept %d: want 25 of the burst and the "+
			"one after five minutes", ed.changed, len(got))
	}
}

func TestSeriesFlushLagKeepsTwoThenOnePerFlush(t *testing.T) {
	t.Parallel()
	var entries []replay.Entry
	for i := range 6 {
		entries = append(entries, noteAt(judgeAt(i), "BackOff",
			fmt.Sprint("m", i)))
	}
	entries = append(entries, noteAt(judgeAt(40), "BackOff", "late"))
	got := messagesOf(seriesFlushLag(entries).entries)
	if !reflect.DeepEqual(got, []string{"m0", "m1", "late"}) {
		t.Errorf("kept %v", got)
	}
}

func TestLateStartRelistsEarlierStateAndSignalsTheSync(t *testing.T) {
	t.Parallel()
	log := replay.Log{Start: judgeAt(0), Entries: []replay.Entry{
		stateAt(judgeAt(1), inventory.Observed, degradedPod, "Pending"),
		stateAt(judgeAt(2), inventory.Observed, degradedPod, "Running"),
		stateAt(judgeAt(3), inventory.Changed, degradedPod, ""),
		stateAt(judgeAt(6), inventory.Observed, degradedPod, "Failed"),
	}}
	in := degradeInput{log: log, e: expectation{Name: "x"}}
	got := lateStart(in, "late-start", "t", judgeAt(4))
	if len(got) != 1 || !got[0].opts.SyncAt.Equal(judgeAt(4)) {
		t.Fatalf("degradations = %+v, want one syncing at 10:04", got)
	}
	entries := got[0].log.Entries
	if len(entries) != 2 || !entries[0].At.Equal(judgeAt(4)) ||
		entries[0].Observation.Kind != inventory.Observed ||
		!entries[1].At.Equal(judgeAt(6)) {
		t.Errorf("entries = %+v: want the latest state at the sync, "+
			"no change, then the later entry", entries)
	}
}

func TestWatchGapDropsTheWindowThenRelistsFinalStates(t *testing.T) {
	t.Parallel()
	other := entityID("pod", "shop", "web-0")
	probe := stateAt(judgeAt(3), inventory.Observed,
		entityID("apiserver", "", "x"), "down")
	probe.Observation.Source = "probe"
	entries := []replay.Entry{
		stateAt(judgeAt(0), inventory.Observed, degradedPod, "Running"),
		stateAt(judgeAt(0), inventory.Observed, other, "Running"),
		stateAt(judgeAt(2), inventory.Observed, degradedPod, "Pending"),
		stateAt(judgeAt(3), inventory.Observed, degradedPod, "Failed"),
		probe,
		stateAt(judgeAt(4), inventory.Gone, other, ""),
		stateAt(judgeAt(20), inventory.Observed, degradedPod, "Failed"),
	}
	ed := gapEntries(entries, judgeAt(1), judgeAt(10))
	var window []replay.Entry
	for _, en := range ed.entries {
		if en.At.Equal(judgeAt(10)) {
			window = append(window, en)
		}
	}
	if len(window) != 2 || len(ed.entries) != 6 {
		t.Fatalf("%d relisted, %d entries: want the pod's last state "+
			"and the removal at 10:10, and the probe as it came",
			len(window), len(ed.entries))
	}
	if !slices.ContainsFunc(ed.entries, func(en replay.Entry) bool {
		return en.Observation.Source == "probe" && en.At.Equal(judgeAt(3))
	}) {
		t.Error("the probe inside the gap was dropped: kwatch's own " +
			"probes do not come through a watch")
	}
	for _, en := range window {
		o := en.Observation
		pending := o.Kind == inventory.Observed &&
			o.Attributes["phase"] == inventory.Text("Pending")
		if pending || o.Source == "probe" {
			t.Errorf("relist holds a stale or non-informer state: %+v", o)
		}
	}
}

func TestDropKindKeepsEventsAboutTheKind(t *testing.T) {
	t.Parallel()
	entries := []replay.Entry{
		stateAt(judgeAt(0), inventory.Observed, degradedPod, "Running"),
		noteAt(judgeAt(1), "Failed", "x"),
	}
	ed := dropKind(entries, "pod")
	if ed.changed != 1 || len(ed.entries) != 1 || !isNote(ed.entries[0]) {
		t.Errorf("edit = %+v: want the pod gone and its event kept", ed)
	}
}

func TestDegradationsAreReproducible(t *testing.T) {
	t.Parallel()
	log, e := loadScenario(t, "bad-rollout")
	a, b := degradationsOf(log, e, replay.Result{}),
		degradationsOf(log, e, replay.Result{})
	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("%d and %d degradations", len(a), len(b))
	}
	for i := range a {
		if a[i].family != b[i].family || a[i].label != b[i].label ||
			!reflect.DeepEqual(a[i].log, b[i].log) {
			t.Errorf("degradation %d differs between runs", i)
		}
	}
}

func TestHonestyHitsJudgeCauseAndPages(t *testing.T) {
	t.Parallel()
	api := entityID("deployment", "shop", "api")
	node := entityID("node", "", "n1")
	e := expectation{Name: "x", Root: api.String(), Tier: "notify"}
	told := func(root inventory.EntityID, tier incident.Tier) replay.Result {
		p := causedIncident("inc-1", root, 0.9)
		p.Tier = tier
		return replay.Result{
			Decisions: []incident.Decision{announceDecision(p)},
			Times:     []time.Time{judgeAt(1)}}
	}
	base := told(api, incident.Notify)
	if hits := honestyHits(e, nil, base, base, ""); len(hits) != 0 {
		t.Errorf("an unchanged replay has hits: %+v", hits)
	}
	hits := honestyHits(e, nil, base, told(node, incident.Notify),
		"")
	if len(hits) != 1 || hits[0].kind != "wrong-cause" {
		t.Errorf("hits = %+v, want a wrong cause", hits)
	}
	if pageAllowance(e, 0) != 0 || pageAllowance(
		expectation{Root: api.String(), Tier: "page"}, 0) != 1 {
		t.Error("only a page-tier label allows its page")
	}
}
