package explain

// plainCallTimeout is a call whose only words are that it timed out:
// "redis error: timed out" (Python's socket timeout), "wget: download
// timed out" (BusyBox). Nothing says a connection was made, so it may
// be a connect nobody answered, as a dropped packet leaves. A read, a
// query or a statement that timed out names what it waited for, and a
// connection was made first.
const plainCallTimeout = `(?m:^|: |\bdownload )timed out\b`
