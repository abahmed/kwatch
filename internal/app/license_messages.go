package app

import (
	"time"

	"github.com/abahmed/kwatch/internal/license"
	"github.com/abahmed/kwatch/internal/notification"
)

// Every sentence kwatch says about its license is in this file: the
// channel messages, and the lines of /health, /readyz and the log.

// refusalText is why a license was refused and what to do about it.
type refusalText struct{ reason, action string }

const actionRegister = "Run the installer to register it again."

// refusalTexts words every verdict of the license server.
var refusalTexts = map[license.Verdict]refusalText{
	license.VerdictReleased: {
		"this cluster was released from its account", actionRegister},
	license.VerdictRevoked: {
		"its license was revoked", "Write to support@kwatch.dev."},
	license.VerdictOtherCluster: {
		"its license is in use on another cluster",
		"Run the installer to register this one."},
	license.VerdictKeyReplaced: {
		"its license key was replaced",
		"Run the installer and paste the new key."},
	license.VerdictExpired: {
		"its license ended", "Continue at app.kwatch.dev."},
	license.VerdictUnknownLicense: {
		"its license no longer exists", actionRegister},
	license.VerdictOtherAccount: {
		"this cluster is registered to another account",
		"Ask them to release it at app.kwatch.dev."},
}

var (
	noKeyText = refusalText{
		"from 2.0 it needs a license key, free during early access",
		"Run the installer or get one at app.kwatch.dev."}
	invalidKeyText = refusalText{
		"its license key is not valid",
		"Run the installer and paste the key again."}
	unreachableText = refusalText{
		"it cannot reach api.kwatch.dev",
		"Allow port 443, or set app.proxyURL."}
)

// textFor is why st does not watch, or will stop watching.
func textFor(st license.Status) refusalText {
	switch st.State {
	case license.StateNoKey:
		return noKeyText
	case license.StateInvalid:
		return invalidKeyText
	case license.StateRefused, license.StateEnding:
		if text, ok := refusalTexts[st.Verdict]; ok {
			return text
		}
	}
	return unreachableText
}

func (t refusalText) String() string { return t.reason + ". " + t.action }

// dayText is a date as the messages write it: 15 March.
func dayText(at time.Time) string { return at.UTC().Format("2 January") }

func notWatchingMessage(st license.Status) string {
	return notification.MarkerNotify +
		" kwatch is not watching this cluster: " + textFor(st).String()
}

func stoppedMessage(st license.Status) string {
	return notification.MarkerNotify +
		" kwatch stopped watching this cluster: " + textFor(st).String()
}

func stopsMessage(st license.Status, at time.Time) string {
	return notification.MarkerNotify + " kwatch stops watching this " +
		"cluster on " + dayText(at) + ": " + textFor(st).String()
}

func freeEndsMessage(at time.Time) string {
	return notification.MarkerLow + " kwatch is free on this cluster " +
		"until " + dayText(at) + ". To keep it after that: $9 per month " +
		"at app.kwatch.dev."
}

// licenseLine is the license's line on /health and in the log, "" while
// there is nothing to say. A line for a kwatch that does not watch
// starts with notReadyPrefix and is also the answer of /readyz.
func licenseLine(st license.Status) string {
	switch {
	case st.State == license.StateNoKey:
		return notReadyPrefix + "no license key; run the installer or " +
			"set the license Secret"
	case st.State == license.StatePending:
		return notReadyPrefix + "cannot reach api.kwatch.dev:443; retrying"
	case !st.State.Watching():
		return notReadyPrefix + textFor(st).String()
	case st.State == license.StateEnding:
		return "watching until " + dayText(st.StopsAt) + ": " +
			textFor(st).String()
	case unrenewed(st):
		return "license not renewed since " + dayText(st.RenewedAt) +
			"; running until " + dayText(st.GraceUntil)
	}
	return ""
}

const notReadyPrefix = "not ready: "

// checkingLine is the line of a pod that leads, or is about to, before it
// knows whether its license lets it watch.
const checkingLine = notReadyPrefix + "checking the license"
