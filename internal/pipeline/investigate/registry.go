package investigate

import (
	"context"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Investigation budgets. Reads from the model are fast; a read that
// calls the API gets more time. MaxBudget is the deadline of a whole
// plan, and the most any budget may take.
const (
	MaxBudget       = 10 * time.Second
	modelReadBudget = time.Second
	apiReadBudget   = 3 * time.Second
	crashReadBudget = 5 * time.Second
)

// check reads one kind of evidence. applies decides whether it runs for
// an incident; leads, when set, whether it may give the channel summary,
// and summary reads that summary. A check with a summary reports it as
// its section too, so nothing is read twice.
type check struct {
	name  string
	title string
	// budget bounds the reads.
	budget  time.Duration
	applies func(incident.Incident, inventory.Reader) bool
	read    func(context.Context, Sources, incident.Incident) []incident.Section
	leads   func(incident.Incident, inventory.Reader) bool
	summary func(context.Context, Sources, incident.Incident) Result
	// adds marks a check whose summary evidence joins the lead's
	// without leading: a look that settles a close call.
	adds bool
	// quiet leaves the report without a section when the read found
	// nothing, instead of an "absent" one.
	quiet bool
	// silent also leaves out the section of a summary that found
	// nothing.
	silent bool
}

// checks are in priority order. The root-kind investigators come first
// and the first that leads gives the summary, so the specific kinds come
// before the broad crash kind: a node root with crashing pods is
// summarized as a node. The report checks follow.
var checks = append(leadChecks(), reportChecks()...)

// leadChecks are the root-kind investigators. Each runs when it leads.
func leadChecks() []check {
	return []check{
		leader(incident.CheckAdmission, "Webhook", apiReadBudget,
			isAdmissionRoot, readAdmission),
		withRead(leader(incident.CheckRegistry, "Image pull",
			modelReadBudget, isRegistryRoot, readRegistry), readPullFacts),
		withRead(leader(incident.CheckConfig, "Secrets and ConfigMaps",
			modelReadBudget, isConfigRoot, readConfig), readConfigKeys),
		nodeCheck(),
		leader(incident.CheckScheduling, "Scheduling", modelReadBudget,
			isSchedulingRoot, readScheduling),
		crashCheck(),
		probeLogCheck(),
		closeCallCheck(),
		servicePathCheck(),
		leader(incident.CheckInitWait, "Init container output",
			apiReadBudget, isInitWaitRoot, readInitWait),
	}
}

// leader is a check that runs exactly when it may lead.
func leader(
	name, title string, budget time.Duration,
	leads func(incident.Incident) bool,
	summary func(context.Context, Sources, incident.Incident) Result,
) check {
	byIncident := func(p incident.Incident, _ inventory.Reader) bool {
		return leads(p)
	}
	return check{name: name, title: title, budget: budget,
		applies: byIncident, leads: byIncident, summary: summary}
}

// crashCheck reads the previous run of the incident's containers. It
// leads for a crash mode, and for any member container whose last run
// ended with a non-zero exit, whatever its exit family (a segfault, an
// abort) or the incident's state (flapping included): the previous
// log is where such a container says why it stopped.
func crashCheck() check {
	leads := func(p incident.Incident, model inventory.Reader) bool {
		return isCrashRoot(p) || hasErrorExit(p, model)
	}
	return check{name: incident.CheckCrash, title: "Crash output",
		budget: crashReadBudget, applies: leads, leads: leads,
		summary: readCrash}
}

// withRead adds a report read to a leading check; its facts join the
// check's own section.
func withRead(
	c check,
	read func(context.Context, Sources, incident.Incident) []incident.Section,
) check {
	c.read = read
	return c
}

// applicable returns every check that applies to p, in priority order.
// None is left out for a count: a crash looping Deployment with a
// volume, a Service, an Ingress and an autoscaler needs fourteen, and
// the last of them read what proves a cause, such as what its release
// changed. The cost stays bounded all the same: the registry holds each
// check once, each read has its own budget and the plan a deadline
// (MaxBudget), the investigator's slots bound the API reads of all
// plans together (maxAPIReads), and Bounded caps the report.
func applicable(p incident.Incident, model inventory.Reader) []check {
	var out []check
	for _, c := range checks {
		if c.applies(p, model) {
			out = append(out, c)
		}
	}
	return out
}

// leadOf is the index of the first check that leads p, or -1.
func leadOf(
	p incident.Incident, model inventory.Reader, planned []check,
) int {
	for i, c := range planned {
		if c.leads != nil && c.leads(p, model) {
			return i
		}
	}
	return -1
}

// Failure modes by investigator kind. A mode matches its own name and
// every finer mode: "CrashLoop" matches "CrashLoop.HighFrequency".
var (
	admissionModes = []detection.Mode{detection.ModeWebhook,
		detection.ModeInvalidPolicy}
	registryModes = []detection.Mode{detection.ModeImagePull}
	configModes   = []detection.Mode{detection.ModeCreateErrorConfig,
		detection.ModeMissingSecret, detection.ModeMissingConfigMap}
	schedulingModes = []detection.Mode{detection.ModeUnschedulable,
		detection.ModePending, detection.ModeSchedulingGated}
	crashModes = []detection.Mode{detection.ModeCrashLoop,
		detection.ModeOOMKilled, detection.ModeRestarting,
		detection.ModeError, detection.ModeInitError, detection.ModeFailed,
		detection.ModeJobFailed, detection.ModeProbeStartup}
)

func isAdmissionRoot(p incident.Incident) bool {
	return p.Root.Kind == kube.KindMutatingWebhook ||
		p.Root.Kind == kube.KindValidatingHook ||
		hasMode(p, admissionModes)
}

func isRegistryRoot(p incident.Incident) bool {
	return p.Root.Kind == kube.KindRegistry || hasMode(p, registryModes)
}

func isConfigRoot(p incident.Incident) bool {
	return isConfigKind(p.Root.Kind) || hasMode(p, configModes)
}

func isNodeRoot(p incident.Incident) bool {
	return p.Root.Kind == kube.KindNode
}

func isSchedulingRoot(p incident.Incident) bool {
	return hasMode(p, schedulingModes)
}

func isCrashRoot(p incident.Incident) bool {
	return hasMode(p, crashModes)
}

// hasErrorExit reports a container of the incident that restarted
// after a run that ended with a non-zero exit code.
func hasErrorExit(p incident.Incident, model inventory.Reader) bool {
	return len(erroredContainers(model, p)) > 0
}

func isConfigKind(kind inventory.Kind) bool {
	return kind == kube.KindConfigMap || kind == kube.KindSecret
}

// hasMode reports whether the incident or one of its members fails in
// one of modes.
func hasMode(p incident.Incident, modes []detection.Mode) bool {
	if modeIn(p.Mode, modes) {
		return true
	}
	for _, m := range p.Members {
		if modeIn(m.Mode, modes) {
			return true
		}
	}
	return false
}

func modeIn(mode detection.Mode, modes []detection.Mode) bool {
	for _, m := range modes {
		if mode.Within(m) {
			return true
		}
	}
	return false
}
