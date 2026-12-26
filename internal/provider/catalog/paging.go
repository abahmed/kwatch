package catalog

// pagingProviders are the paging services: they page a person and keep
// the alert open by key until a resolve closes it. Issue trackers,
// webhooks and AWS SNS also keep one alert per key, but they page
// nobody, so they are not listed. The dashboard's "on-call" wording
// reads this list.
var pagingProviders = map[string]bool{
	"alerta": true, "datadog": true, "goalert": true, "ilert": true,
	"incident.io": true, "incidentio": true, "newrelic": true,
	"opsgenie": true, "pagerduty": true, "rootly": true,
	"sensugo": true, "signl4": true,
	"splunk": true, "splunkoncall": true, "squadcast": true,
	"zenduty": true,
}

// PagesPerson reports whether the channel (any case) is one of a paging
// service that pages a person.
func PagesPerson(name string) bool {
	return pagingProviders[TypeOf(name)]
}
