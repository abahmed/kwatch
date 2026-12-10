package mcp

// tool is one entry of tools/list. Every tool is read-only.
type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations"`
}

// Tool names.
const (
	nameList   = "list_incidents"
	nameGet    = "get_incident"
	nameStatus = "cluster_status"
)

// maxLimit and defaultLimit bound list_incidents.
const (
	maxLimit     = 25
	defaultLimit = 10
)

func str(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func schema(props map[string]any, required ...string) map[string]any {
	out := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func toolList() []tool {
	readOnly := map[string]any{"readOnlyHint": true,
		"destructiveHint": false, "idempotentHint": true,
		"openWorldHint": false}
	state := str("active (default) or resolved")
	state["enum"] = []string{"active", "resolved"}
	limit := map[string]any{"type": "integer", "minimum": 1,
		"maximum": maxLimit, "description": "how many, up to 25"}
	return []tool{
		{Name: nameList, Annotations: readOnly,
			Description: "List kwatch incidents, newest first.",
			InputSchema: schema(map[string]any{
				"namespace": str("only this namespace"),
				"workload":  str("only the workload with this name"),
				"state":     state,
				"since": str("only resolved incidents newer than " +
					"this, such as 24h"),
				"limit": limit,
			})},
		{Name: nameGet, Annotations: readOnly,
			Description: "Get one incident: its cause, evidence, " +
				"changes, history and recurrence.",
			InputSchema: schema(map[string]any{
				"id": str("the incident id from list_incidents"),
			}, "id")},
		{Name: nameStatus, Annotations: readOnly,
			Description: "Show what kwatch watches, when it last " +
				"scanned and how its alert channels are doing.",
			InputSchema: schema(map[string]any{})},
	}
}
