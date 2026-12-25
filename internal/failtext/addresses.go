package failtext

// AddressesUsedUp are lower-case words of a network plugin that has no
// address left for a pod: "no IP addresses available" is host-local and
// Cilium, "failed to assign an IP address" the AWS VPC CNI.
var AddressesUsedUp = []string{
	"no ip addresses available", "failed to allocate for range",
	"failed to assign an ip address", "out of ip addresses", "no free ip",
}
