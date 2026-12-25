package compose

import (
	"strconv"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// proofWords word one piece of evidence from its code and numbers. A
// proof without a code is written as its text; an empty result drops
// it.
func proofWords(p rootcause.Proof) string {
	if p.Code == "" {
		return p.Text
	}
	if write, ok := proofWriters[p.Code]; ok {
		return write(p)
	}
	return proofPhrases[p.Code]
}

// proofWriters word the proofs whose numbers or fields shape the
// sentence.
var proofWriters = map[rootcause.ProofCode]func(rootcause.Proof) string{
	rootcause.ProofDependentsFail: func(p rootcause.Proof) string {
		return dependentWords(p.Count, p.Total)
	},
	rootcause.ProofErrorsName: func(p rootcause.Proof) string {
		return errorWords(p.Count, p.Total)
	},
	rootcause.ProofCoOnset: func(p rootcause.Proof) string {
		switch {
		case p.Total == 0 && p.Count == 2:
			return "they started failing at the same time"
		case p.Total == 0:
			return "all started failing at the same time"
		case p.Count == 2:
			return "they started failing " + secondsWords(p.Total) +
				" apart"
		}
		return "all started failing within " + secondsWords(p.Total)
	},
	rootcause.ProofWorkloadsMeet: func(p rootcause.Proof) string {
		if p.Count == 2 {
			return "both failing apps use it"
		}
		return "all " + numberWord(p.Count) + " failing apps use it"
	},
	rootcause.ProofFillsDisks: func(p rootcause.Proof) string {
		return "its pods hold most of the disk in use on " +
			numberWord(p.Count) + " nodes"
	},
	rootcause.ProofExhaustsMemory: func(p rootcause.Proof) string {
		if p.Count == 1 {
			return "the kernel killed its process for memory there"
		}
		return "the kernel killed its process for memory on " +
			numberWord(p.Count) + " nodes"
	},
	rootcause.ProofChanged: func(p rootcause.Proof) string {
		return changedFieldsWords(p.Fields)
	},
	rootcause.ProofNamesMissingService: func(p rootcause.Proof) string {
		if len(p.Fields) < 3 {
			return ""
		}
		return "there is no Service " + p.Fields[0] + " in " + p.Fields[1] +
			"; Service " + p.Fields[2] + ", which it named before, exists"
	},
	rootcause.ProofOwnDNS: func(p rootcause.Proof) string {
		text := "its pods no longer use the cluster's own DNS " +
			"settings and names do not resolve in them"
		if len(p.Fields) == 2 {
			text += "; Service " + p.Fields[0] + " in " + p.Fields[1] +
				" exists"
		}
		return text
	},
	rootcause.ProofCallerWaits: func(p rootcause.Proof) string {
		if len(p.Fields) < 4 {
			return ""
		}
		return "service " + p.Fields[1] + ", which " + p.Fields[0] +
			" calls, has no ready pod: its pods wait for " +
			kindWord(inventory.Kind(p.Fields[2])) + " " + p.Fields[3]
	},
	rootcause.ProofPartlyLoaded: func(p rootcause.Proof) string {
		who := numberWord(p.Count) + " of its " +
			numberWord(p.Count+p.Total) + " pods"
		if p.Count == 1 && len(p.Fields) == 1 {
			who = "pod " + p.Fields[0]
		}
		return "only " + who + " started since and reads the new " +
			"content; " + plural(p.Total, "older pod") + " still " +
			verb(p.Total, "runs", "run") + " the old one"
	},
	rootcause.ProofPortNotServed: func(p rootcause.Proof) string {
		if len(p.Fields) < 2 {
			return ""
		}
		ports := p.Fields[1:]
		word := " only has port "
		if len(ports) > 1 {
			word = " only has ports "
		}
		return "its failed calls go to service " + p.Fields[0] +
			" on port " + strconv.Itoa(p.Count) +
			", but that service" + word + strings.Join(ports, ", ")
	},
	rootcause.ProofVolumeDenied: func(p rootcause.Proof) string {
		if len(p.Fields) < 2 {
			return ""
		}
		return "the volume at " + p.Fields[0] +
			" is used as " + p.Fields[1]
	},
	rootcause.ProofCalleeReady: func(p rootcause.Proof) string {
		if len(p.Fields) == 0 {
			return ""
		}
		return "service " + p.Fields[0] + " itself has ready pods"
	},
	rootcause.ProofLimitHit: func(p rootcause.Proof) string {
		return "its memory use reached " + strconv.Itoa(p.Count) +
			"% of the limit"
	},
	rootcause.ProofBaseline: func(p rootcause.Proof) string {
		return "it deviates " + strconv.Itoa(p.Count) +
			"% from its baseline"
	},
}

// proofPhrases word the proofs that need no numbers. A code missing
// here and in proofWriters is dropped: it only ever speaks against a
// cause, and writers show supporting proof only.
var proofPhrases = map[rootcause.ProofCode]string{
	// Timing alone convinces nobody reading the note.
	rootcause.ProofBeganBefore:     "",
	rootcause.ProofRootObserved:    "",
	rootcause.ProofNothingUpstream: "nothing it depends on is failing",
	rootcause.ProofCreated:         "it was created shortly before",
	rootcause.ProofSiblingsHealthy: "replicas that do not depend on it " +
		"are healthy",
	rootcause.ProofRevertRecovered: "reverting its change brought the " +
		"apps that use it back",
	rootcause.ProofFailedAfterChange: "the apps that use it " +
		"failed soon after it changed",
	rootcause.ProofNewRevisionFails: "only the new revision fails; the " +
		"previous one stays healthy",
}

// dependentWords writes "the one app that uses it is failing", "every
// app that uses it is failing" or "two of the three apps that use it are
// failing".
func dependentWords(n, of int) string {
	switch {
	case of == 1 && n == 1:
		return "the one app that uses it is failing"
	case n == of:
		return "every app that uses it is failing"
	}
	return numberWord(n) + " of the " + numberWord(of) + " apps that " +
		"use it " + verb(n, "is", "are") + " failing"
}

// errorWords writes "the error mentions it", "every error mentions it"
// or "two of the four errors mention it".
func errorWords(n, of int) string {
	switch {
	case of == 1 && n == 1:
		return "the error mentions it"
	case n == of:
		return "every error mentions it"
	}
	return numberWord(n) + " of the " + numberWord(of) + " errors " +
		verb(n, "mentions", "mention") + " it"
}

// changedFieldsWords words a change by the fields it touched: "its
// selector changed shortly before".
func changedFieldsWords(paths []string) string {
	if len(paths) == 0 {
		return "it changed shortly before"
	}
	var fields []string
	for _, path := range paths {
		fields = append(fields, lastSegment(path))
	}
	return "its " + joinAnd(fields, maxNamed) + " changed shortly before"
}

// secondsWords is "4 seconds", or "1 second".
func secondsWords(n int) string {
	if n == 1 {
		return "1 second"
	}
	return strconv.Itoa(n) + " seconds"
}
