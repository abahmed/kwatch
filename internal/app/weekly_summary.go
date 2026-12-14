package app

import (
	"context"
	"slices"
	"time"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/notification/compose"
	"github.com/abahmed/kwatch/internal/provider/catalog"
)

// weeklyCheckInterval is how often the summary checks the clock.
const weeklyCheckInterval = time.Minute

// weeklyTickSave is how often the "kwatch is running" stamp is written.
const weeklyTickSave = 5 * time.Minute

// weeklySummary sends the weekly summary: one message a week to one
// channel, from the incident view. It runs only on the leader, inside
// the pipeline, so one replica sends. The record lives in the state file
// on the data volume, which is one ReadWriteOnce claim the next leader
// mounts, so a restart or a new leader does not send a week twice. With
// persistence.emptyDir the record goes with the Pod, and a new Pod may
// send a week again; a silence the next leader finds in the record is a
// real gap (the volume moves), not a false one.
type weeklySummary struct {
	cfg   config.WeeklySummary
	now   func() time.Time
	store weeklyStore
	// ready reports that the first sync finished, so the incidents are as
	// they are now and not as they were saved.
	ready func() bool
	// incidents are the incidents of the latest published view.
	incidents func() []incident.Incident
	writer    func() compose.Writer
	// providers are the configured provider names in delivery order.
	providers func() []string
	send      func(notification.Message)

	record  weeklyRecord
	loaded  bool
	savedAt time.Time
}

// run checks the clock until ctx ends.
func (w *weeklySummary) run(ctx context.Context, tick <-chan time.Time) {
	for {
		w.check(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
	}
}

// check notes that kwatch runs and acts on the schedule.
func (w *weeklySummary) check(ctx context.Context) {
	if ctx.Err() != nil || !w.ready() {
		return
	}
	now := w.now()
	if !w.loaded {
		record, err := w.store.load()
		if err != nil {
			klog.ErrorS(err, "weekly summary record unreadable")
		}
		w.record, w.loaded = record, true
		w.record.seen(now, compose.WeeklyMinGap)
		w.persist(now, true)
	} else {
		w.record.seen(now, compose.WeeklyMinGap)
		w.persist(now, false)
	}
	action, scheduled := weeklyDecide(now, w.cfg, w.record.Handled)
	switch action {
	case weeklySend:
		w.sendWeek(now, scheduled)
	case weeklySkip:
		klog.InfoS("weekly summary skipped: the scheduled time passed "+
			"while kwatch was not running", "component", "weekly summary")
		w.handled(now, scheduled)
	}
}

// sendWeek writes and queues the summary of the week ending now.
func (w *weeklySummary) sendWeek(now, scheduled time.Time) {
	channel, ok := w.channel()
	if !ok {
		klog.InfoS("weekly summary skipped: no alert channel is "+
			"configured", "component", "weekly summary")
		w.handled(now, scheduled)
		return
	}
	incidents := w.incidents()
	msg, has := w.writer().WeeklySummary(compose.WeeklyInput{
		Now: now, Since: weeklyKnownSince(w.record.FirstRun, incidents),
		Incidents: incidents, Gaps: w.record.Gaps, Channel: channel,
	})
	if !has {
		klog.InfoS("weekly summary skipped: nothing opened or resolved",
			"component", "weekly summary")
		w.handled(now, scheduled)
		return
	}
	w.send(msg)
	klog.InfoS("weekly summary queued", "component", "weekly summary",
		"channel", channel, "lines", len(msg.Doc))
	w.handled(now, scheduled)
}

// handled records the week as done and saves at once.
func (w *weeklySummary) handled(now, scheduled time.Time) {
	w.record.Handled = scheduled
	w.persist(now, true)
}

// channel is the provider that gets the summary: the configured one when
// it is active, else the first. A Community edition has one provider, so
// the choice among several is Pro's by itself.
func (w *weeklySummary) channel() (string, bool) {
	names := w.providers()
	if len(names) == 0 {
		return "", false
	}
	// A paging provider skips plain messages, so it never gets the summary.
	if w.cfg.Channel != "" && slices.Contains(names, w.cfg.Channel) &&
		!catalog.PagesPerson(w.cfg.Channel) {
		return w.cfg.Channel, true
	}
	for _, name := range names {
		if !catalog.PagesPerson(name) {
			return name, true
		}
	}
	return "", false
}

func (w *weeklySummary) persist(now time.Time, force bool) {
	if !force && now.Sub(w.savedAt) < weeklyTickSave {
		return
	}
	if err := w.store.save(w.record); err != nil {
		klog.ErrorS(err, "weekly summary record not saved")
		return
	}
	w.savedAt = now
}

// weeklyKnownSince is the earliest time kwatch can speak for: when the
// summary first ran or the oldest incident it remembers opened,
// whichever is earlier.
func weeklyKnownSince(
	first time.Time, incidents []incident.Incident,
) time.Time {
	since := first
	note := func(t time.Time) {
		if !t.IsZero() && (since.IsZero() || t.Before(since)) {
			since = t
		}
	}
	for _, inc := range incidents {
		note(inc.Opened)
		for _, o := range inc.History {
			note(o.Opened)
		}
	}
	return since
}
