package explain

import "regexp"

// conversionWebhookFailed is the API server's answer when the conversion
// webhook of a CustomResourceDefinition cannot convert an object, in
// lower case: "conversion webhook for acme.example/v1, kind=widget
// failed: ..." or "... returned invalid converted object ...".
const conversionWebhookFailed = `conversion webhook for \S*/\S+, ` +
	`kind=\S+ (?:failed|returned)`

// authorizerWebhookFailed is the API server's own words for an
// authorization webhook it could not call, or that answered what no
// review allows.
const authorizerWebhookFailed = `failed to make webhook authorizer ` +
	`request|webhook subject access review returned`

// otherWebhookKind matches a failure of a webhook that admits nothing:
// a conversion or an authorization webhook.
var otherWebhookKind = regexp.MustCompile(conversionWebhookFailed + `|` +
	authorizerWebhookFailed)
