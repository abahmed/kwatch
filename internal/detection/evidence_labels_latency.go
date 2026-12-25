package detection

const (
	// EvidenceSlowRequests is how many requests were slow, "90 of 140".
	EvidenceSlowRequests = "slow requests"
	// EvidenceSlowBound is the duration they took longer than, "1s".
	EvidenceSlowBound = "slower than"
	// EvidenceSlowSource is where they were counted.
	EvidenceSlowSource = "counted by"
)
