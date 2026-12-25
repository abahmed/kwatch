package explain

import (
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// What a check of one of two close causes found (kube.CauseCheck).
const (
	// ProofNoAnswer says the cause does not answer kwatch either.
	ProofNoAnswer rootcause.ProofCode = "no-answer-to-check"
	// ProofLogNamesChange says the failing pods' log names what the
	// cause changed.
	ProofLogNamesChange rootcause.ProofCode = "log-names-change"
	// ProofOwnError says the cause's own log shows an error.
	ProofOwnError rootcause.ProofCode = "own-log-error"
	// ProofCheckedFine says the check found nothing wrong with the cause.
	ProofCheckedFine rootcause.ProofCode = "checked-fine"
)

// Weights of a check. A check runs only between causes about as likely as
// each other. One that finds a cause at fault is direct evidence and
// settles it; one that finds nothing wrong only breaks the tie, by more
// than rootcause.RivalMargin, as the check may have looked too late.
const (
	CheckedBlamesWeight = 0.2
	CheckedClearsWeight = 0.08
)

// checkedCodes are the proofs of the checks that speak for a cause.
var checkedCodes = map[kube.CauseCheckKind]rootcause.ProofCode{
	kube.CheckedConnection: ProofNoAnswer,
	kube.CheckedLogNames:   ProofLogNamesChange,
	kube.CheckedOwnLog:     ProofOwnError,
}

// CheckProof reports the proof of a check that found a cause at fault.
func CheckProof(code rootcause.ProofCode) bool {
	for _, known := range checkedCodes {
		if code == known {
			return true
		}
	}
	return false
}

func init() {
	scorers = append(scorers, scorer{"checked", scoreChecked})
}

// scoreChecked weighs the checks kwatch ran on the cause during this
// failure. One of an earlier failure says nothing about this one.
func scoreChecked(v *view, c *candidate) outcome {
	direct := c.direct()
	if len(direct) == 0 {
		return outcome{}
	}
	start := v.startOf(direct[0]).t
	if start.IsZero() {
		return outcome{}
	}
	for _, check := range kube.CauseChecksOf(
		v.s.Model.Notes(c.id, start)) {
		code, known := checkedCodes[check.Kind]
		switch {
		case !known:
		case check.Blames:
			return outcome{weight: CheckedBlamesWeight, code: code,
				text: "a check of it found it at fault"}
		default:
			return outcome{weight: -CheckedClearsWeight,
				code: ProofCheckedFine,
				text: "a check of it found nothing wrong"}
		}
	}
	return outcome{}
}
