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
