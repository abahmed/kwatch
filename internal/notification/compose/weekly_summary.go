package compose

import (
	"fmt"
	"strings"

	"github.com/abahmed/kwatch/internal/notification"
)

// WeeklySummary writes the weekly summary of in: one message, at most
// weeklyMaxLines lines, facts only. ok is false when nothing that people
// were told about opened or resolved in the window; nothing is sent
// then, not even "all clear".
func (w Writer) WeeklySummary(
	in WeeklyInput,
) (msg notification.Message, ok bool) {
	facts := collectWeekly(in)
	if facts.empty() {
		return notification.Message{}, false
	}
	link := ""
	if base := w.dashboardBase(); base != "" {
		link = base + "/issues"
	}
	sections := weeklySections(facts)
	fitWeekly(sections, weeklyFixedLines(facts, link))
	head := []string{weeklyHead(w.Cluster, in), weeklyCounts(facts)}
	if len(facts.gaps) > 0 {
		head = append(head, gapLine(facts.gaps, facts.now))
	}
	msg = notification.Message{
		Key: notification.WeeklyKeyPrefix +
			in.Now.UTC().Format("20060102T150405Z"),
		Revision: 1, Opens: true, Target: in.Channel,
		Route: notification.Route{Severity: "info"},
		Title: weeklySubject(w.Cluster, facts),
		Lines: head[:2],
	}
	msg.Short = msg.Title
	msg.Doc, msg.Note = weeklyBody(head, sections, link)
	return msg, true
}

// weeklyBody writes the blocks and the plain text of the message: the
// lead lines, each non-empty section, then the dashboard link.
func weeklyBody(
	head []string, sections []*weeklySection, link string,
) ([]notification.Block, string) {
	var blocks []notification.Block
	var text []string
	for _, line := range head {
		blocks = append(blocks, para(line))
		text = append(text, line)
	}
	for _, s := range sections {
		if len(s.lines) == 0 {
			continue
		}
		blocks = append(blocks, heading(s.label))
		text = append(text, "", s.label)
		for _, line := range s.written()[1:] {
			blocks = append(blocks, para(line))
			text = append(text, line)
		}
	}
	if link != "" {
		blocks = append(blocks, notification.Block{
			Kind: notification.Para, Apart: true, Spans: []notification.Span{
				notification.LinkSpan(listLinkLabel, link)}})
		text = append(text, "", listLinkLabel+": "+link)
	}
	return blocks, strings.Join(text, "\n")
}

func para(text string) notification.Block {
	return notification.Block{Kind: notification.Para,
		Spans: []notification.Span{{Text: text}}}
}

func heading(text string) notification.Block {
	return notification.Block{Kind: notification.Heading,
		Spans: []notification.Span{{Text: text}}}
}

// weeklySubject is the mail subject and push title.
func weeklySubject(cluster string, f weeklyFacts) string {
	name := "kwatch weekly summary"
	if cluster != "" {
		name += ", " + cluster
	}
	return fmt.Sprintf("%s: %d opened, %d resolved", name, f.opened,
		f.resolved)
}

// weeklySections are the blocks after the lead, in their fixed order.
// A block with nothing to show has no lines and is dropped.
func weeklySections(f weeklyFacts) []*weeklySection {
	repeated := &weeklySection{label: "Repeated"}
	lines := repeatedLines(f.repeated)
	repeated.lines, repeated.more = cut(lines, weeklyMaxRepeated)
	longest := &weeklySection{label: "Longest"}
	if f.longest != nil {
		longest.lines = []string{longestLine(*f.longest, f.now)}
	}
	open := &weeklySection{label: fmt.Sprintf("Open now (%d)", len(f.open))}
	var items []string
	for _, o := range f.open {
		items = append(items, o.label+", since "+stamp(o.since, f.now))
	}
	open.lines, open.more = cut(items, weeklyMaxOpen)
	return []*weeklySection{repeated, longest, open}
}

func cut(lines []string, limit int) ([]string, int) {
	if len(lines) <= limit {
		return lines, 0
	}
	return lines[:limit], len(lines) - limit
}

// weeklyFixedLines counts the lines every summary has: the lead, the
// counts, the gap and the link.
func weeklyFixedLines(f weeklyFacts, link string) int {
	n := 2
	if len(f.gaps) > 0 {
		n++
	}
	if link != "" {
		n++
	}
	return n
}

// fitWeekly trims the longest block until the message fits the line
// limit, so the summary never grows past weeklyMaxLines.
func fitWeekly(sections []*weeklySection, fixed int) {
	for {
		total, widest := fixed, (*weeklySection)(nil)
		for _, s := range sections {
			if len(s.lines) == 0 {
				continue
			}
			total += s.size()
			if len(s.lines) > 1 &&
				(widest == nil || len(s.lines) > len(widest.lines)) {
				widest = s
			}
		}
		if total <= weeklyMaxLines || widest == nil {
			return
		}
		widest.lines = widest.lines[:len(widest.lines)-1]
		widest.more++
	}
}
