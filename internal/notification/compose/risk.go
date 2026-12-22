package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// weightRisk ranks a risk's cost below usage facts and above a quoted
// error: it explains why the failure hurt, not what failed.
const weightRisk = 0.5

// maxRiskSentences bounds how many risks one note names.
const maxRiskSentences = 2

// riskSentences say what a configuration risk is, when the failure in
// front of the reader touches it: a probe failing on a workload with no
// readiness probe. Each says only what is so now, never what the risk
// will do. A risk the failure does not touch stays in the digest where
// the risk detector reported it.
func riskSentences(f caseFacts) []sentence {
	if onlyAdvisory(f.members) {
		return nil
	}
	var out []sentence
	for _, m := range f.members {
		if !m.Advisory || m.Entity != f.p.Root ||
			len(out) == maxRiskSentences {
			continue
		}
		if text := riskCost(f, m.Reason); text != "" {
			out = append(out, sentence{part: partConsequence,
				weight: weightRisk, text: text})
		}
	}
	return out
}

// riskCost words one risk when the incident touches it, as a fact about
// the workload; "" when it does not.
func riskCost(f caseFacts, risk string) string {
	switch risk {
	case reasons.RiskNoReadinessProbe:
		// A crashed container is unready anyway; the probe matters for
		// a running one that cannot serve.
		if anyMemberMode(f, detection.ModeProbe, detection.ModeActiveProbe) {
			return "It has no readiness probe, so Kubernetes sends it " +
				"traffic while the container runs."
		}
	case reasons.RiskNoMemoryLimit:
		if killedAtLimit(f) {
			// The killed container has a limit; others do not matter.
			return ""
		}
		if anyMemberMode(f, detection.ModeOOMKilled) || memoryEviction(f) ||
			causeRuleIs(f, explain.RuleNodeMemoryPressure,
				explain.RuleNodeOvercommitted) {
			return "Its containers have no memory limit, so nothing " +
				"caps their memory use."
		}
	case reasons.RiskSingleReplica:
		if anyMemberMode(f, detection.ModeCrashLoop, detection.ModeNotReady,
			detection.ModeUnavailable, detection.ModeNoEndpoints) {
			return "It runs a single replica."
		}
	case reasons.RiskMutableImageTag:
		if f.p.Cause == nil && anyMemberMode(f, detection.ModeCrashLoop) {
			return "Its image has no fixed tag."
		}
	}
	return ""
}

// killedAtLimit reports a container killed for memory that has a memory
// limit of its own.
func killedAtLimit(f caseFacts) bool {
	for _, m := range failing(f.members) {
		if m.Reason == reasons.OOMKilled &&
			evidence(m, detection.EvidenceMemoryLimit) != "" {
			return true
		}
	}
	return false
}

// anyMemberMode reports whether a failing member shows one of modes, or
// a finer mode below it.
func anyMemberMode(f caseFacts, modes ...detection.Mode) bool {
	for _, m := range f.members {
		if m.Advisory {
			continue
		}
		for _, mode := range modes {
			if m.Mode == mode || strings.HasPrefix(string(m.Mode),
				string(mode)+".") {
				return true
			}
		}
	}
	return false
}

// causeRuleIs reports whether the incident's cause came from one of the
// named rows.
func causeRuleIs(f caseFacts, rules ...string) bool {
	if f.p.Cause == nil {
		return false
	}
	for _, rule := range rules {
		if f.p.Cause.Rule == rule {
			return true
		}
	}
	return false
}

// memoryEviction reports a member evicted because the node was low on
// memory. An eviction for ephemeral storage or disk says nothing of the
// workload's memory limit.
func memoryEviction(f caseFacts) bool {
	for _, m := range failing(f.members) {
		if m.Mode != detection.ModeEvicted && m.Reason != reasons.Evicted {
			continue
		}
		if strings.Contains(evidence(m, "message"),
			"low on resource: memory") {
			return true
		}
	}
	return false
}

// isRiskReason reports a configuration risk's reason. A risk is never
// why an incident alerts: the reasons an incident's route names (which
// providers show and route by, and the decision log records) are its
// failures only. A digest's list of risks routes by them on its own.
func isRiskReason(reason string) bool {
	return strings.HasPrefix(reason, reasons.RiskPrefix)
}

// withoutRisks drops risk reasons from a route an earlier version
// persisted with them.
func withoutRisks(list []string) []string {
	var out []string
	for _, r := range list {
		if !isRiskReason(r) {
			out = append(out, r)
		}
	}
	return out
}
