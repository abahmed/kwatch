// Package livemsg keeps one chat message per incident for the channels
// that can edit a message but have no quiet thread to reply in (Telegram,
// Discord): the announcement stays, and its message is edited to show the
// current status and the latest update.
package livemsg
