package compose

import (
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
)

// testAlertText ends the message of a Pod that fails on purpose.
const testAlertText = "This is a test alert."

// asTest says on msg that its problem is a test, when d says so.
func asTest(
	d incident.Decision, msg notification.Message,
) notification.Message {
	if !d.Facts.TestPod {
		return msg
	}
	msg.Test = true
	msg.AppendNotice(testAlertText)
	return msg
}
