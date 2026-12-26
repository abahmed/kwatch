package api

// ConfirmationReceiver is implemented by providers that add the fix
// confirmation of a recovery to the thread of the incident (Slack). No
// other provider takes it: a confirmation is never a message of its own,
// and a pager or an issue tracker, which already closed the incident,
// hears nothing more.
type ConfirmationReceiver interface {
	TakesConfirmations() bool
}
