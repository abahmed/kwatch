package alertmanager

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
)

// payloadVersion is the only webhook payload version kwatch reads.
const payloadVersion = "4"

// Payload is the Alertmanager webhook body. Unknown fields are ignored.
type Payload struct {
	Version           string            `json:"version"`
	GroupKey          string            `json:"groupKey"`
	TruncatedAlerts   int               `json:"truncatedAlerts"`
	Status            string            `json:"status"`
	Receiver          string            `json:"receiver"`
	GroupLabels       map[string]string `json:"groupLabels"`
	CommonLabels      map[string]string `json:"commonLabels"`
	CommonAnnotations map[string]string `json:"commonAnnotations"`
	ExternalURL       string            `json:"externalURL"`
	Alerts            []Alert           `json:"alerts"`
}

// Alert is one alert of a group.
type Alert struct {
	Status       string            `json:"status"`
	Labels       map[string]string `json:"labels"`
	Annotations  map[string]string `json:"annotations"`
	StartsAt     time.Time         `json:"startsAt"`
	EndsAt       time.Time         `json:"endsAt"`
	GeneratorURL string            `json:"generatorURL"`
	Fingerprint  string            `json:"fingerprint"`
}

// Alert statuses.
const (
	StatusFiring   = "firing"
	StatusResolved = "resolved"
)

var (
	errNotJSON = errors.New("payload is not JSON")
	errVersion = errors.New("unsupported payload version")
)

// parsePayload decodes body and checks the version.
func parsePayload(body []byte) (Payload, error) {
	var p Payload
	if err := json.Unmarshal(body, &p); err != nil {
		return Payload{}, errNotJSON
	}
	if p.Version != payloadVersion {
		return Payload{}, errVersion
	}
	return p, nil
}

// identity is the key an alert keeps one record under: the group and the
// alert's fingerprint, or a hash of its sorted labels when Alertmanager
// sent none.
// maxFingerprint and maxGroupKey bound the identifiers Alertmanager
// sends before kwatch stores or shows them.
const (
	maxFingerprint = 128
	maxGroupKey    = 256
)

func identity(groupKey string, a Alert) string {
	return groupKey + "|" + fingerprintOf(a)
}

// fingerprintOf is the alert's fingerprint, or a stable stand-in made
// from its labels.
func fingerprintOf(a Alert) string {
	if f := strings.TrimSpace(a.Fingerprint); f != "" {
		if len(f) > maxFingerprint {
			// Keep distinct long fingerprints distinct after the clip.
			return clip(f, maxFingerprint-17) + "-" + hashHex(f)
		}
		return f
	}
	keys := make([]string, 0, len(a.Labels))
	for k := range a.Labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k + "=" + a.Labels[k] + "\x00")
	}
	return "labels-" + hashHex(b.String())
}
