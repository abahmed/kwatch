// Package failtext knows how programs word a failed call: refused, timed
// out, a name that does not exist, a certificate that is not trusted. It
// is the one place that does. The engine, the log readers, the
// investigation and the messages build their patterns from it, so a
// phrase added here is understood everywhere at once.
package failtext
