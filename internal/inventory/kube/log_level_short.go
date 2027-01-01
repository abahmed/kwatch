package kube

import "regexp"

// The three-letter levels .NET loggers write (VRB, DBG, INF, WRN, ERR,
// FTL), upper-case only so that ordinary words never match.
// logLevelShortLead is the bracket at the start of the line, alone or
// after the time: "[WRN]", "[14:38:09 INF ]". logLevelShortPrefix is a
// bare "INF " or "INF|" that starts the line or follows its timestamp.
// logLevelShort is a bracket anywhere ("... +00:00 [ERR] ...").
var (
	logLevelShortLead = regexp.MustCompile(
		`^\[(?:[^\[\]]*\s)?(` + shortWords + `)(?:\s*\]|\s+\[)`)
	logLevelShortPrefix = regexp.MustCompile(
		`^(?:\d{4}[-/]\d\d[-/]\d\d[T ][\d:.,]+(?:Z|[+-]\d\d:?\d\d)?` +
			`(?:\s+(?:[+-]\d\d:?\d\d\s+)?|\|))?` +
			`(` + shortWords + `)(?:[|\s]|$)`)
	logLevelShort = regexp.MustCompile(
		`\[(?:[^\[\]]*\s)?(` + shortWords + `)\s*\]`)
)

const shortWords = `VRB|DBG|INF|WRN|ERR|FTL`

// shortLevels names each three-letter level by its full word.
var shortLevels = map[string]string{"VRB": "trace", "DBG": "debug",
	"INF": "info", "WRN": "warn", "ERR": "error", "FTL": "fatal"}

// shortLevel is the full word of the first three-letter level one of
// res finds in line, "" without one.
func shortLevel(line string, res ...*regexp.Regexp) string {
	for _, re := range res {
		if m := re.FindStringSubmatch(line); m != nil {
			return shortLevels[m[1]]
		}
	}
	return ""
}

// LineLevel is the explicit level a log line carries, as a lower-case
// word ("info", "warn", "error"), "" without one.
func LineLevel(line string) string {
	return levelWord(line)
}

// belowWarning reports a level word that is neither error nor warning.
func belowWarning(level string) bool {
	return level != "" && !AtLeastWarning(level)
}

// AtLeastWarning reports a level word (LineLevel) of warning or worse.
func AtLeastWarning(level string) bool {
	isError, _ := levelIsError(level)
	return isError || isWarning(level)
}
