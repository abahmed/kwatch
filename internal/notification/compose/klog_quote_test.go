package compose

import (
	"strings"
	"testing"
)

func TestKlogMessageIsNotQuotedTwice(t *testing.T) {
	got := plainQuotes(quoted(`"unsafe credential in config" err="x"`))
	if want := `"unsafe credential in config err="x""`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestLongPostgresErrorKeepsTheServersAnswer(t *testing.T) {
	got := quoted(`psql: error: connection to server at "pg" ` +
		`(10.96.174.53), port 5432 failed: FATAL:  sorry, too many ` +
		`clients already` + strings.Repeat(" and more", 20))
	if !strings.Contains(got, "pg:5432: FATAL:  sorry, too many clients") {
		t.Errorf("the answer was cut away: %s", got)
	}
}
