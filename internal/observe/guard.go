package observe

import (
	"errors"
	"net"
	"net/http"
	"syscall"
)

// errRefusedAddress: a discovered Service leads to an address kwatch
// does not dial.
var errRefusedAddress = errors.New("blocked: address refused")

// WithAddressGuard makes every read of a discovered Service refuse the
// addresses refuse names, checked on the address dialled, so a name (an
// ExternalName Service, a rebinding answer) cannot lead elsewhere. A
// configured URL is the operator's choice and is not restricted.
func (d *Detector) WithAddressGuard(refuse func(net.IP) bool) *Detector {
	d.refuse = refuse
	return d
}

// client returns the client that reads f.
func (d *Detector) client(f Found) *Client {
	if !f.discovered || d.hc != nil || d.refuse == nil {
		return NewClient(f.Endpoint, d.hc)
	}
	return NewClient(f.Endpoint, guardedClient(d.refuse))
}

// guardedClient uses no proxy, which would dial on kwatch's behalf, and
// keeps no connection, so every read checks the address again.
func guardedClient(refuse func(net.IP) bool) *http.Client {
	dialer := &net.Dialer{Control: func(
		_, address string, _ syscall.RawConn,
	) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil || refuse(net.ParseIP(host)) {
			return errRefusedAddress
		}
		return nil
	}}
	return &http.Client{Timeout: RequestTimeout, Transport: &http.Transport{
		DialContext: dialer.DialContext, DisableKeepAlives: true}}
}
