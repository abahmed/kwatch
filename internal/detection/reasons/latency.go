package reasons

// ServiceSlow is a Service whose requests stayed slow beside a cause
// read directly; ServiceSlowUnexplained is the same with none.
const (
	ServiceSlow            = "ServiceSlow"
	ServiceSlowUnexplained = "ServiceSlowUnexplained"
)
