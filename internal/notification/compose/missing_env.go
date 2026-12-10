package compose

import "github.com/abahmed/kwatch/internal/detection"

// missingEnvSentences say which environment variable the failing
// container's error names and that its workload's pod template does not
// declare it: "STRIPE_KEY is not in the env of deployment/checkout." A
// release that removed it is already told by the change sentence, so
// this stays quiet then.
func missingEnvSentences(f caseFacts) []sentence {
	if !f.ok || blamedChange(f) != nil {
		return nil
	}
	for _, m := range failing(f.members) {
		if said := evidence(m, detection.EvidenceMissingEnv); said != "" {
			return []sentence{proof(weightCalledService,
				endSentence(said))}
		}
	}
	return nil
}
