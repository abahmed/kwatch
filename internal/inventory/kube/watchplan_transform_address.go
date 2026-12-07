package kube

// The status cache keeps what a Gateway API object says about public
// addresses, and nothing else of those fields: a route's hostnames and
// the path of each rule match, a Gateway listener's protocol and
// hostname. Without them a route publishes no address (routeAddresses,
// gatewayListeners). The fields are matched by name, as the rest of the
// spec subset is; one that is no list is left to keepSpecField.

// pruneHostnames keeps the hostnames of a route.
func pruneHostnames(value any) any {
	items, ok := value.([]any)
	if !ok {
		return keptSpecField("hostnames", value)
	}
	out := make([]any, 0, len(items))
	for _, item := range bounded(items) {
		if host, ok := item.(string); ok && isScalar(host) {
			out = append(out, host)
		}
	}
	return out
}

// pruneListeners keeps the protocol and hostname of each listener: TLS
// settings and allowed routes stay out.
func pruneListeners(value any) any {
	items, ok := value.([]any)
	if !ok {
		return keptSpecField("listeners", value)
	}
	out := make([]any, 0, len(items))
	for _, item := range bounded(items) {
		out = append(out, scalarFields(item, "protocol", "hostname"))
	}
	return out
}

// pruneMatches keeps the path of each route match: a match without a
// path stays, as an empty one, since it matches every path. It reports
// false when there is no match.
func pruneMatches(value any) ([]any, bool) {
	items, _ := value.([]any)
	out := make([]any, 0, len(items))
	for _, item := range bounded(items) {
		match, _ := item.(map[string]any)
		kept := map[string]any{}
		if path, ok := match["path"].(map[string]any); ok {
			kept["path"] = scalarFields(path, "type", "value")
		}
		out = append(out, kept)
	}
	return out, len(out) > 0
}

// scalarFields are the named fields of an object that hold a scalar.
func scalarFields(value any, fields ...string) map[string]any {
	object, _ := value.(map[string]any)
	kept := map[string]any{}
	for _, field := range fields {
		if v, found := object[field]; found && isScalar(v) {
			kept[field] = v
		}
	}
	return kept
}

// bounded cuts a list to the most entries an address attribute holds.
func bounded(items []any) []any {
	return items[:min(len(items), maxPortEntries)]
}

// keptSpecField is what keepSpecField keeps of a field, nil when it
// keeps nothing.
func keptSpecField(key string, value any) any {
	if kept, ok := keepSpecField(key, value); ok {
		return kept
	}
	return nil
}
