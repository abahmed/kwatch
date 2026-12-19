package detection

// Evidence label of an object a tool removed on purpose.
const (
	// EvidenceDisruptedBy is the event in which a tool (an autoscaler,
	// a node provisioner) says it removed the object, quoted as the
	// tool wrote it; or, for a tool that records its targets (a chaos
	// experiment, an upgrade plan), the tool's object that names it.
	EvidenceDisruptedBy = "disrupted by"
)
