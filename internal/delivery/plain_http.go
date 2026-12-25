package delivery

import (
	"slices"
	"strings"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/provider/catalog"
)

// credentialSettings are the settings that hold what a provider signs in
// with, in lower case.
var credentialSettings = []string{"token", "apikey", "password", "apitoken",
	"accesstoken", "routingkey", "servicekey"}

// warnPlainHTTP logs a provider that sends its credential to an http://
// address, where anyone on the way can read it. The webhook provider
// knows more ways to sign in and warns on its own.
func warnPlainHTTP(name string, settings map[string]interface{}) {
	if catalog.TypeOf(name) != "webhook" && sendsCredentialInClear(settings) {
		klog.InfoS("provider sends credentials over plain http; use https",
			"provider", name)
	}
}

func sendsCredentialInClear(settings map[string]interface{}) bool {
	plain, credential := false, false
	for key, value := range settings {
		text, ok := value.(string)
		if !ok || text == "" {
			continue
		}
		plain = plain || strings.HasPrefix(strings.ToLower(
			strings.TrimSpace(text)), "http://")
		credential = credential || slices.Contains(credentialSettings,
			strings.ToLower(key))
	}
	return plain && credential
}
