package kube

import "regexp"

// LeadershipLost is how a program that runs as an elected leader words,
// in lower case, that it stops because it could not renew its Lease: the
// client-go text of controllers and operators, and of the control plane.
const LeadershipLost = `leader ?election lost|leader election lease lost|` +
	`lost leader(?:ship| election)|leadership (?:was |has been )?lost`

var leadershipLost = regexp.MustCompile(`(?i)` + LeadershipLost)

// klogHeader is the header of a klog line up to the message: it says
// when and from which source line, not what.
var klogHeader = regexp.MustCompile(
	`^[IWEF]\d{4} [\d:.]+\s+\d+ \S+:\d+\] `)

// IsLeadershipLost reports a line that says the program stops because it
// is no longer the leader.
func IsLeadershipLost(line string) bool {
	return leadershipLost.MatchString(line)
}
