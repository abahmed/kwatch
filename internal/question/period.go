package question

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Period kinds.
const (
	periodNow   = "now"
	periodPast  = "past"
	PeriodDated = "dated"
)

// Exported period kinds for callers.
const (
	PeriodNow  = periodNow
	PeriodPast = periodPast
)

// Period is the time a question is about.
type Period struct {
	// Name is the rule's word, such as yesterday or 8h.
	Name string
	// Kind is PeriodNow, PeriodPast or PeriodDated.
	Kind string
	// From and To bound a dated period; zero otherwise.
	From, To time.Time
}

// ReadPeriod reads the period of a question, as seen from now in zone.
func ReadPeriod(q string, now time.Time, zone *time.Location) Period {
	if zone == nil {
		zone = time.UTC
	}
	q = strings.ReplaceAll(strings.ToLower(q), "’", "'")
	q = beforeDoing.ReplaceAllString(q, "")
	name := periodName(q)
	if name == periodNow || name == periodPast {
		return Period{Name: name, Kind: name}
	}
	from, to, ok := bounds(name, q, now.In(zone))
	if !ok {
		return Period{Name: periodPast, Kind: periodPast}
	}
	if to.After(now) {
		to = now.In(zone)
	}
	return Period{Name: name, Kind: PeriodDated, From: from, To: to}
}

func bounds(name, q string, now time.Time) (from, to time.Time, ok bool) {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0,
		now.Location())
	week := day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0,
		now.Location())
	switch name {
	case "today":
		return day, now, true
	case "overnight":
		return day.Add(-6 * time.Hour), day.Add(9 * time.Hour), true
	case "yesterday":
		return day.AddDate(0, 0, -1), day, true
	case "weekend":
		saturday := day.AddDate(0, 0, -(int(day.Weekday())+1)%7)
		return saturday, saturday.AddDate(0, 0, 2), true
	case "thisweek":
		return week, now, true
	case "lastweek":
		return week.AddDate(0, 0, -7), week, true
	case "thismonth":
		return month, now, true
	case "lastmonth":
		return month.AddDate(0, -1, 0), month, true
	case "clock":
		return clockBounds(q, now)
	}
	return datedBounds(name, q, now, day)
}

func datedBounds(name, q string, now, day time.Time) (
	from, to time.Time, ok bool,
) {
	if weekday, found := strings.CutPrefix(name, "day:"); found {
		from = lastWeekday(day, weekday, strings.Contains(q, "last "+weekday))
		if strings.Contains(q, "since "+weekday) {
			return from, now, true
		}
		return from, from.AddDate(0, 0, 1), true
	}
	if month, found := strings.CutPrefix(name, "month:"); found {
		return monthBounds(month, now)
	}
	n, err := strconv.Atoi(name[:len(name)-1])
	if err != nil {
		return from, to, false
	}
	length := time.Duration(n) * time.Hour
	if strings.HasSuffix(name, "d") {
		length *= 24
	}
	return now.Add(-length), now, true
}

// lastWeekday is the latest such day, today included unless the
// question says "last".
func lastWeekday(day time.Time, name string, notToday bool) time.Time {
	back := 0
	for ; back < 7; back++ {
		d := day.AddDate(0, 0, -back)
		if strings.EqualFold(d.Weekday().String(), name) &&
			!(notToday && back == 0) {
			return d
		}
	}
	return day.AddDate(0, 0, -7)
}

func monthBounds(name string, now time.Time) (from, to time.Time, ok bool) {
	first, months := time.Month(0), 1
	if len(name) == 2 && name[0] == 'q' {
		first, months = time.Month(int(name[1]-'1')*3+1), 3
	}
	for m := time.January; m <= time.December && first == 0; m++ {
		if strings.EqualFold(m.String(), name) {
			first = m
		}
	}
	if first == 0 {
		return from, to, false
	}
	from = time.Date(now.Year(), first, 1, 0, 0, 0, 0, now.Location())
	if from.After(now) {
		from = from.AddDate(-1, 0, 0)
	}
	return from, from.AddDate(0, months, 0), true
}

var clockTime = regexp.MustCompile(
	`(at|around|since|after|before|about)?\s*\b(\d{1,2})` +
		`(?::?(\d\d))?\s?(am|pm)?\b`)

// clockBounds is the latest time of day the question names: from then
// on for since and after, the three hours before for before, else an
// hour around it.
func clockBounds(q string, now time.Time) (from, to time.Time, ok bool) {
	m := clockTime.FindStringSubmatch(q)
	if m == nil {
		return from, to, false
	}
	hour, _ := strconv.Atoi(m[2])
	minute, _ := strconv.Atoi(m[3])
	if hour > 23 || minute > 59 {
		return from, to, false
	}
	at := latest(now, hour, minute, m[4])
	switch m[1] {
	case "since", "after":
		return at, now, true
	case "before":
		return at.Add(-3 * time.Hour), at, true
	}
	return at.Add(-time.Hour), at.Add(time.Hour), true
}

// latest is the last time the clock showed hour:minute. Without am or
// pm both readings of a small hour count.
func latest(now time.Time, hour, minute int, half string) time.Time {
	hours := []int{hour}
	switch {
	case half == "pm":
		hours = []int{hour%12 + 12}
	case half == "am":
		hours = []int{hour % 12}
	case hour >= 1 && hour <= 12:
		hours = []int{hour % 12, hour%12 + 12}
	}
	var best time.Time
	for _, h := range hours {
		at := time.Date(now.Year(), now.Month(), now.Day(), h, minute, 0, 0,
			now.Location())
		if at.After(now) {
			at = at.AddDate(0, 0, -1)
		}
		if at.After(best) {
			best = at
		}
	}
	return best
}
