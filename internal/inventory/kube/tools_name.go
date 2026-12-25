package kube

// ToolName is the name of the tool that owns an API group, as users
// know it ("cert-manager"). It is empty for a group no tool owns and for
// one shared by several tools, whose objects cannot be told apart by
// group alone.
func ToolName(group string) string {
	name := ""
	for _, tool := range Tools {
		if tool.Group != group {
			continue
		}
		if name != "" {
			return ""
		}
		name = tool.Name
	}
	return name
}

// ToolGroup reports an API group that belongs to a tool or that an object
// of one names (Use.Group).
func ToolGroup(group string) bool {
	for _, tool := range Tools {
		if tool.Group == group {
			return true
		}
		for _, use := range tool.Uses {
			if use.Group == group {
				return true
			}
		}
	}
	return false
}
