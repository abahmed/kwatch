package api

// ThreadSwitch is implemented by providers that keep one chat thread per
// incident. DisableThreads makes the provider send every message of an
// incident as a new top-level message, the way a provider without
// threads does. It is called once, before the provider sends anything.
type ThreadSwitch interface {
	DisableThreads()
}

// ConfirmationReceiver is implemented by providers that add the fix
// confirmation of a recovery to the thread of the incident (Slack). No
// other provider takes it: a confirmation is never a message of its own,
// and a pager or an issue tracker, which already closed the incident,
// hears nothing more.
type ConfirmationReceiver interface {
	TakesConfirmations() bool
}
