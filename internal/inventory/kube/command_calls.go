package kube

import (
	"regexp"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
)

// A program often gets the address of what it calls in its command line
// ("--upstream=http://orders:8080", a shell line with "curl
// http://api.shop.svc"). Only words no other reading fits are taken: a
// URL, or a full cluster name of a Service.

// commandURL is a URL in the words of a command: its scheme, and its
// host with the port. clusterName is a Service's full name without one.
var (
	commandURL = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+]*)://` +
		`(?:[^\s/@'"]*@)?([a-z0-9][a-z0-9.-]*(?::\d{2,5})?)`)
	clusterName = regexp.MustCompile(`(?i)(?:^|[\s'"=,])` +
		`((?:[a-z0-9-]+\.){2,3}svc(?:\.[a-z0-9-]+)*(?::\d{2,5})?)`)
)

// commandAddresses are the addresses the words of a command hold, as
// "scheme://host:port" or "host:port", without user, password or path.
// Reading them again gives the same list.
func commandAddresses(command, args []string) []string {
	var out []string
	add := func(address string) {
		if !slices.Contains(out, address) &&
			len(out) < maxPodDependencies {
			out = append(out, address)
		}
	}
	line := strings.Join(slices.Concat(command, args), " ")
	for _, m := range commandURL.FindAllStringSubmatch(line, -1) {
		add(m[1] + "://" + m[2])
	}
	for _, m := range clusterName.FindAllStringSubmatch(line, -1) {
		add(m[1])
	}
	return out
}

// commandWords is what is kept of a container's command: the flags that
// name a driver, the addresses it calls, and every word of a program that
// only serves a store's numbers.
func commandWords(c *corev1.Container) []string {
	if storeExporter(c.Image) {
		words, more := redactWords(c.Command, c.Args)
		return slices.Concat(words, more)
	}
	return append(driverWords(c.Command, c.Args),
		commandAddresses(c.Command, c.Args)...)
}
