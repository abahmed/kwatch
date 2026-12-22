package certreload

import (
	"crypto/tls"
	"os"
	"sync"
	"time"
)

// Reloader loads the key pair again when either file changes, so a
// certificate renewed in its Secret is served without a restart.
type Reloader struct {
	cert, key string

	mu      sync.Mutex
	loaded  *tls.Certificate
	modTime time.Time
}

// New reads the pair from two PEM files on the first Get.
func New(cert, key string) *Reloader {
	return &Reloader{cert: cert, key: key}
}

// Get is a tls.Config.GetCertificate.
func (c *Reloader) Get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	newest, err := c.newest()
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loaded != nil && !newest.After(c.modTime) {
		return c.loaded, nil
	}
	pair, err := tls.LoadX509KeyPair(c.cert, c.key)
	if err != nil {
		if c.loaded != nil {
			// A half-written renewal: keep serving the last good pair.
			return c.loaded, nil
		}
		return nil, err
	}
	c.loaded, c.modTime = &pair, newest
	return c.loaded, nil
}

func (c *Reloader) newest() (time.Time, error) {
	var newest time.Time
	for _, name := range []string{c.cert, c.key} {
		info, err := os.Stat(name)
		if err != nil {
			return time.Time{}, err
		}
		if info.ModTime().After(newest) {
			newest = info.ModTime()
		}
	}
	return newest, nil
}
