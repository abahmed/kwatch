package detection

// Evidence labels of a Service whose requests a gateway counted as
// failed.
const (
	// EvidenceGatewayCount is the count, "37 of 40".
	EvidenceGatewayCount = "gateway failed requests"
	// EvidenceGatewayKinds splits it: "5xx 37, 504 2".
	EvidenceGatewayKinds = "gateway answers"
	// EvidenceGatewayLatency is the mean time of a request, "1.2s".
	EvidenceGatewayLatency = "gateway mean latency"
)
