package reasons

// ServiceAddressWrong is a pod whose own settings hold the address of a
// Service that cannot work: a port that Service does not have, or a name
// no Service has while another workload's same setting names one.
const ServiceAddressWrong = "ServiceAddressWrong"
