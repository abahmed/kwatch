package dashboard

import (
	"regexp"
	"strings"
)

// term is a word of Kubernetes with what it means. A state is a word that
// also asks for a list ("what is pending?"), so it is explained only when
// its meaning is asked for.
type term struct {
	words *regexp.Regexp
	state bool
	means string
}

func termOf(words string, state bool, means string) term {
	return term{regexp.MustCompile(`\b(?:` + words + `)\b`), state, means}
}

// terms are the words people meet in alerts and in kubectl. The first
// match wins, so the narrower ones come first.
var terms = []term{
	termOf(`oom ?-?kill\w*|out of memory`, false,
		"OOMKilled means the container was killed because it used more "+
			"memory than its limit, or its node ran out."),
	termOf(`(?:exit )?(?:code |status )?137(?: exit code)?`, false,
		"Exit code 137 means the container was killed by force, most "+
			"often because it used more memory than its limit "+
			"(OOMKilled)."),
	termOf(`(?:exit )?(?:code |status )?139|segfault|sigsegv`, false,
		"Exit code 139 means the program crashed by touching memory that "+
			"is not its own (a segmentation fault)."),
	termOf(`(?:exit )?(?:code |status )?143|sigterm`, false,
		"Exit code 143 means the container was asked to stop (SIGTERM) "+
			"and did. It is normal in a rollout or when scaling down."),
	termOf(`exit (?:code |status )?12[67]`, false,
		"Exit codes 126 and 127 mean the container's start command could "+
			"not run (126) or was not found (127)."),
	termOf(`exit (?:code |status )?1`, false,
		"Exit code 1 means the program stopped itself with an error. Its "+
			"last log lines usually say which."),
	termOf(`exit (?:code |status )?0`, false,
		"Exit code 0 means the program finished without an error."),
	termOf(`exit (?:codes?|status)`, false,
		"The exit code is the number a program leaves when it stops: 0 is "+
			"success and anything else is a failure."),
	termOf(`crash ?-?loop\w*(?: ?back ?-?off)?`, false,
		"CrashLoopBackOff means a container starts, stops and is started "+
			"again, over and over. Kubernetes waits longer before each "+
			"new try, up to 5 minutes."),
	termOf(`image ?pull ?back ?-?off|err ?image ?pull`, false,
		"ImagePullBackOff means the node can't download the container's "+
			"image, so the container can't start. The usual reasons are a "+
			"wrong image name or tag, or missing registry credentials."),
	termOf(`create ?container ?config ?error`, false,
		"CreateContainerConfigError means the container can't start "+
			"because a ConfigMap, a Secret or a key it needs is missing."),
	termOf(`back ?-?off`, false,
		"Back-off means Kubernetes waits before it tries again, longer "+
			"after each failure."),
	termOf(`container ?creating`, true,
		"ContainerCreating means the node is preparing the container: "+
			"pulling its image and mounting its volumes."),
	termOf(`evict\w*`, true,
		"Evicted means the pod was removed from its node, most often "+
			"because the node ran low on memory or disk. Its workload "+
			"starts a new pod in its place."),
	termOf(`unschedulable|failed ?scheduling`, true,
		"Unschedulable means no node can take the pod: too little free "+
			"CPU or memory, or a rule that keeps the pod off the nodes."),
	termOf(`pending`, true,
		"Pending means the pod is accepted but not running yet: it waits "+
			"for a node, for its image or for a volume."),
	termOf(`terminating`, true,
		"Terminating means the pod was told to stop and is still shutting "+
			"down."),
	termOf(`(?:memory|disk|pid|node) ?pressure`, true,
		"Pressure means a node is running low on memory, disk or process "+
			"IDs. The node may then evict pods to protect itself."),
	termOf(`no (?:ready )?endpoints?`, true,
		"A service with no endpoints has no ready pod behind it, so "+
			"requests to it fail."),
	termOf(`0/\d+(?: ready)?|not ?ready|unready`, true,
		"Not ready means the pod is running but has not passed its "+
			"readiness check, so it gets no traffic from its service."),
	termOf(`liveness(?: probes?)?`, false,
		"A liveness probe checks that a container still works. When it "+
			"keeps failing, Kubernetes restarts the container."),
	termOf(`readiness(?: probes?)?`, false,
		"A readiness probe checks that a container can take traffic. "+
			"While it fails, the pod gets no requests from its service."),
	termOf(`startup probes?`, false,
		"A startup probe gives a slow container time to start. The other "+
			"probes wait until it passes."),
	termOf(`throttl\w*`, true,
		"Throttling means the container wants more CPU than its limit, so "+
			"it is slowed down. It is not killed for it."),
	termOf(`config ?maps?`, false,
		"A ConfigMap holds settings that pods read as variables or files."),
	termOf(`stateful ?sets?`, false,
		"A StatefulSet runs pods that keep their name and their storage, "+
			"such as databases."),
	termOf(`daemon ?sets?`, false,
		"A DaemonSet runs one copy of a pod on every node it matches."),
	termOf(`replica ?sets?`, false,
		"A ReplicaSet keeps a number of equal pods running. A Deployment "+
			"makes a new one for each version."),
	termOf(`cron ?jobs?`, false,
		"A CronJob starts a Job on a schedule."),
	termOf(`deployments?`, false,
		"A Deployment keeps a number of equal pods running and replaces "+
			"them step by step when the version changes."),
	termOf(`namespaces?`, false,
		"A namespace is a named part of the cluster that groups workloads."),
	termOf(`(?:hpa|horizontal pod autoscalers?)`, false,
		"An HPA adds or removes pods by itself as the load changes."),
	termOf(`(?:pdb|(?:pod )?disruption budgets?)`, false,
		"A pod disruption budget says how many pods must stay up while "+
			"nodes are drained or updated."),
	termOf(`(?:pvcs?|persistent ?volume ?claims?)`, false,
		"A PVC is a workload's request for storage that outlives its pods."),
	termOf(`ingress(?:es)?`, false,
		"An Ingress sends web requests from outside to services in the "+
			"cluster, by host name and path."),
	termOf(`nodes?`, false,
		"A node is a machine, real or virtual, that runs pods."),
	termOf(`pods?`, false,
		"A pod is the smallest thing Kubernetes runs: one or more "+
			"containers that share a network address."),
}

var (
	// senseWords ask what a word means.
	senseWords = regexp.MustCompile(`\bmean(?:s|ing)?\b|\bdefin(?:e|ition)\b|` +
		`\bstands? for\b|\bthis word\b`)
	// senseForUs asks what a failure does, not what its name means.
	senseForUs = regexp.MustCompile(`\bmeans? (?:for|to) (?:us|me|our|the|` +
		`users?|customers?|clients?)\b`)
	// explainWord asks for the sense of the word right after it.
	explainWord = regexp.MustCompile(`\bexplain (?:to me |me )?` +
		`(?:what )?(?:an? |the |this )?$`)
	// alsoAsks is a second question after the word.
	alsoAsks = regexp.MustCompile(`\band (?:is|are|what|how)\b(.*)`)
	repairIt = regexp.MustCompile(`\b(?:do|fix|solve)\b`)
	// asksWhatIs and asksHowBad hold the word between them and the end.
	asksWhatIs = regexp.MustCompile(`\bwh?at(?:'?s| is| are) (?:an? |the )?$`)
	articleIs  = regexp.MustCompile(`\bwh?at(?:'?s| is) an? $`)
	asksHowBad = regexp.MustCompile(`^(?:is|are) (?:an? )?$`)
	howBad     = regexp.MustCompile(`^ (?:always |really |that )?(?:bad|` +
		`serious|normal|dangerous|an? (?:problem|error))[?.! ]*$`)
	sentenceEnd = regexp.MustCompile(`^(?: pods?| errors?| state| status)?` +
		`(?:[?.!, ]*$| and\b|[?.,!] )`)
)

// explains answers what a word means; it reports whether it did.
func (q asked) explains(out *AskResponse) bool {
	if whyWords.MatchString(q.text) || senseForUs.MatchString(q.text) {
		return false
	}
	for _, t := range terms {
		at := t.words.FindStringIndex(q.text)
		if at == nil {
			continue
		}
		before, after := q.text[:at[0]], q.text[at[1]:]
		sense := senseWords.MatchString(q.text)
		if q.subject.name == "" && !sense {
			sense = explainWord.MatchString(before) ||
				articleIs.MatchString(before) &&
					sentenceEnd.MatchString(after) ||
				!t.state && (asksWhatIs.MatchString(before) &&
					sentenceEnd.MatchString(after) ||
					asksHowBad.MatchString(before) &&
						howBad.MatchString(after))
		}
		if !sense {
			return false
		}
		out.Sure, out.Kind, out.Answer = true, "other", t.means
		out.facts = []string{"other"}
		if more := alsoAsks.FindStringSubmatch(after); more != nil {
			second := "problems"
			if repairIt.MatchString(more[1]) {
				second = "fix"
			}
			q.reply(second, out)
			out.Answer = t.means + " " + out.Answer
		}
		return true
	}
	return false
}

// licenseWords name kwatch's own license when no workload is named.
var licenseWords = regexp.MustCompile(`\blicen[cs]e\b`)

// licenseStates are the license's health reasons in plain words.
var licenseStates = map[string]string{
	"license_no_key":  "kwatch has no license key yet.",
	"license_invalid": "kwatch can't read its license key: it is not valid.",
	"license_pending": "kwatch is still checking its license.",
	"license_refused": "The license server refused kwatch's license.",
	"license_ending":  "kwatch's license ends soon and is not renewed yet.",
	"license_expired": "kwatch's license was not renewed in time.",
}

// ownLicense says how kwatch's license is; it reports whether it was
// asked for.
func (q asked) ownLicense(out *AskResponse) bool {
	if q.subject.name != "" || !licenseWords.MatchString(q.text) ||
		q.s.sources.components.Load() == nil {
		return false
	}
	out.Sure, out.Kind = true, "other"
	out.facts = []string{"other"}
	out.Answer = "kwatch's own license is working. kwatch does not read " +
		"the licenses of other software."
	for _, spot := range q.s.blindSpots() {
		if spot.Part == "license" {
			out.Answer = licenseStates[spot.Reason]
			if out.Answer == "" {
				out.Answer = "kwatch's license needs attention: " +
					strings.ReplaceAll(spot.Reason, "_", " ") + "."
			}
			out.Answer += " The installer's License menu changes it."
		}
	}
	return true
}

// scanWords ask for vulnerabilities, which kwatch never looks for.
var scanWords = regexp.MustCompile(`\b(?:cves?|vulnerab\w+)\b`)

// scanned says that kwatch holds no vulnerabilities; it reports whether
// they were asked for.
func (q asked) scanned(out *AskResponse) bool {
	if !scanWords.MatchString(q.text) {
		return false
	}
	out.Sure, out.Kind = true, "other"
	out.facts = []string{"other"}
	out.Answer = "kwatch does not scan for vulnerabilities or check " +
		"compliance."
	return true
}
