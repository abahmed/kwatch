package detection

// EvidenceReadinessGate labels an unmet pod readiness gate, valued
// "type=status (reason)". A pod stays NotReady until every gate is True,
// even when all its containers are ready. A gate nobody has set yet
// reads "Missing".
const EvidenceReadinessGate = "readiness gate"
