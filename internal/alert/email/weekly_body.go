package email

import (
	"html"
	"strings"

	"github.com/abahmed/kwatch/internal/notification"
)

// weeklyFooter is the one line that ends a weekly summary mail.
const weeklyFooter = "You get this because weekly summary is on in " +
	"kwatch. Turn it off with weeklySummary.enabled: false."

// weeklyText is the plain-text mail of a weekly summary: the same lines
// as the message, then the footer.
func weeklyText(m notification.Message) string {
	return m.NoteText() + "\n\n" + weeklyFooter + "\n"
}

// weeklyHTML is the HTML alternative: one column, no images, no tracking
// and no marketing. Colours follow the system's light or dark mode.
func weeklyHTML(m notification.Message) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><html><head><meta charset="utf-8">` +
		`<meta name="color-scheme" content="light dark"><style>` +
		`body{margin:0;padding:16px;background:#FFFFFF;color:#0E1116;` +
		`font-family:"Instrument Sans",-apple-system,"Segoe UI",` +
		`Helvetica,Arial,sans-serif}` +
		`.c{max-width:560px;margin:0 auto}` +
		`.m{font-family:"Geist Mono",ui-monospace,Menlo,Consolas,` +
		`monospace;font-size:14px}` +
		`.l{color:#5B6270;font-size:13px;margin:16px 0 4px}` +
		`a{color:inherit}` +
		`@media (prefers-color-scheme:dark){body{background:#0E1116;` +
		`color:#F2F3F0}.l{color:#B6BAC2}}</style></head>` +
		`<body><div class="c">`)
	for _, block := range m.Blocks() {
		b.WriteString(weeklyBlockHTML(block))
	}
	b.WriteString(`<p class="l" style="margin-top:24px">` +
		html.EscapeString(weeklyFooter) + `</p></div></body></html>`)
	return b.String()
}

func weeklyBlockHTML(block notification.Block) string {
	if block.Kind == notification.Heading {
		return `<p class="l">` + html.EscapeString(block.Text()) + `</p>`
	}
	var b strings.Builder
	b.WriteString(`<p class="m" style="margin:4px 0">`)
	for _, span := range block.Spans {
		text := html.EscapeString(span.Text)
		if span.Style == notification.Link && span.URL != "" {
			text = `<a href="` + html.EscapeString(span.URL) + `">` +
				text + `</a>`
		}
		b.WriteString(text)
	}
	b.WriteString(`</p>`)
	return b.String()
}
