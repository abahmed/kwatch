package explain

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
)

// webhookCallFailed is the API server's answer when it could not reach
// an admission webhook. The request never reached the webhook's
// judgement, so nothing in it is what was refused.
var webhookCallFailed = regexp.MustCompile(`failed calling webhook`)

// refusedByWebhookCall reports an entity whose error says the API
// server could not call an admission webhook: its creates fail whatever
// its template, so neither its own change nor its failure explains
// what it owns (selfMatch, causeState).
func (v *view) refusedByWebhookCall(effect inventory.EntityID) bool {
	return webhookCallFailed.MatchString(
		strings.ToLower(v.errorText(effect)))
}
