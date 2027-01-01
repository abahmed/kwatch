package question

import (
	"testing"
	"time"
)

// periodNowAt is a Tuesday afternoon.
var periodNowAt = time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)

func TestReadPeriodNames(t *testing.T) {
	for q, want := range map[string]string{
		"is checkout ok":                      "now",
		"anything broken before I go home":    "now",
		"why does it restart every 5 minutes": "now",
		"does it fail every few hours":        "now",
		"is the pod 3 days old":               "now",
		"scale to about 5 pods":               "now",
		"why is it still down again":          "now",
		"did api crash":                       "past",
		"has it happened before":              "past",
		"what broke in the last 3 hours":      "3h",
		"errors over the past two weeks":      "14d",
		"the last hour":                       "1h",
		"past 30 minutes":                     "1h",
		"what happened today":                 "today",
		"anything overnight":                  "overnight",
		"what broke yesterday":                "yesterday",
		"problems over the weekend":           "weekend",
		"how was this week":                   "thisweek",
		"what failed last week":               "lastweek",
		"this month's outages":                "thismonth",
		"last month report":                   "lastmonth",
		"what broke on friday":                "day:friday",
		"outages in march":                    "month:march",
		"what happened around 2pm":            "clock",
		"since 09:30 anything":                "clock",
	} {
		t.Run(q, func(t *testing.T) {
			if got := ReadPeriod(q, periodNowAt, time.UTC).Name; got != want {
				t.Errorf("%q: %s, want %s", q, got, want)
			}
		})
	}
}

func TestReadPeriodBounds(t *testing.T) {
	at := func(month time.Month, day, hour, minute int) time.Time {
		return time.Date(2026, month, day, hour, minute, 0, 0, time.UTC)
	}
	for q, want := range map[string][2]time.Time{
		"today":             {at(12, 29, 0, 0), periodNowAt},
		"yesterday":         {at(12, 28, 0, 0), at(12, 29, 0, 0)},
		"overnight":         {at(12, 28, 18, 0), at(12, 29, 9, 0)},
		"the weekend":       {at(12, 26, 0, 0), at(12, 28, 0, 0)},
		"this week":         {at(12, 28, 0, 0), periodNowAt},
		"last week":         {at(12, 21, 0, 0), at(12, 28, 0, 0)},
		"on friday":         {at(12, 25, 0, 0), at(12, 26, 0, 0)},
		"last tuesday":      {at(12, 22, 0, 0), at(12, 23, 0, 0)},
		"since friday":      {at(12, 25, 0, 0), periodNowAt},
		"last 8 hours":      {at(12, 29, 7, 0), periodNowAt},
		"in march":          {at(3, 1, 0, 0), at(4, 1, 0, 0)},
		"around 2pm":        {at(12, 29, 13, 0), periodNowAt},
		"since 9":           {at(12, 29, 9, 0), periodNowAt},
		"before 11am":       {at(12, 29, 8, 0), at(12, 29, 11, 0)},
		"at 23:00 anything": {at(12, 28, 22, 0), at(12, 29, 0, 0)},
	} {
		t.Run(q, func(t *testing.T) {
			p := ReadPeriod(q, periodNowAt, nil)
			if p.Kind != PeriodDated || !p.From.Equal(want[0]) ||
				!p.To.Equal(want[1]) {
				t.Errorf("%q: %s %v to %v, want %v", q, p.Kind, p.From,
					p.To, want)
			}
		})
	}
}

func TestReadPeriodUsesTheZone(t *testing.T) {
	zone := time.FixedZone("east", 3*3600)
	p := ReadPeriod("yesterday", periodNowAt, zone)
	want := time.Date(2026, 12, 28, 0, 0, 0, 0, zone)
	if !p.From.Equal(want) {
		t.Errorf("from %v, want %v", p.From, want)
	}
}
