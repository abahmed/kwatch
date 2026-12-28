package compose

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/notification"
)

func TestWriterSaysThatATestPodIsATest(t *testing.T) {
	d := announce(unclearIncident(false))
	if plain := (Writer{}).Write(d, at(6, 0)); plain.Test ||
		strings.Contains(notification.Text(plain), testAlertText) {
		t.Fatalf("an ordinary alert is no test: %+v", plain)
	}
	d.Facts.TestPod = true

	msg := Writer{}.Write(d, at(6, 0))

	if !msg.Test || !strings.HasSuffix(msg.Short, testAlertText) ||
		!strings.HasSuffix(notification.Text(msg), testAlertText) {
		t.Fatalf("test alert = %+v", msg)
	}
}
