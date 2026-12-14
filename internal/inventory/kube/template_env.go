package kube

import (
	"regexp"
	"sort"
	"strings"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

// AttrTemplateEnv lists the names of the environment variables a
// workload's pod template declares, sorted and space-separated, with
// EnvFromMark when a container takes whole sources (envFrom) whose keys
// are not read here. Values are never kept. Absent when the template
// declares none.
const AttrTemplateEnv = "template.env"

// EnvFromMark stands in AttrTemplateEnv for variables an envFrom source
// may supply.
const EnvFromMark = "*"

// maxTemplateEnv bounds the names kept for one template.
const maxTemplateEnv = 128

// setTemplateEnv sets AttrTemplateEnv on attrs for the template.
func setTemplateEnv(
	attrs map[string]inventory.Value, template *corev1.PodTemplateSpec,
) {
	seen := map[string]bool{}
	fromSource := false
	containers := append(append([]corev1.Container(nil),
		template.Spec.InitContainers...), template.Spec.Containers...)
	for _, c := range containers {
		for _, env := range c.Env {
			seen[env.Name] = true
		}
		fromSource = fromSource || len(c.EnvFrom) > 0
	}
	if len(seen) == 0 && !fromSource {
		return
	}
	names := make([]string, 0, len(seen)+1)
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) > maxTemplateEnv {
		names = names[:maxTemplateEnv]
		// The list is cut: it can no longer say a variable is absent.
		fromSource = true
	}
	if fromSource {
		names = append(names, EnvFromMark)
	}
	attrs[AttrTemplateEnv] = inventory.Text(strings.Join(names, " "))
}

// TemplateDeclaresEnv reports whether the workload's template names the
// variable. known is false when the template cannot say: it takes an
// envFrom source, or the model has no env list for it.
func TemplateDeclaresEnv(
	r inventory.Reader, workload inventory.EntityID, name string,
) (declared, known bool) {
	attribute, ok := r.Attribute(workload, AttrTemplateHash)
	if !ok || attribute.Value.AsText() == "" {
		return false, false
	}
	list, _ := r.Attribute(workload, AttrTemplateEnv)
	for _, have := range strings.Fields(list.Value.AsText()) {
		if have == EnvFromMark {
			return false, false
		}
		if have == name {
			return true, true
		}
	}
	return false, true
}

// missingEnvLine finds the variable a start error says is missing:
// "required environment variable STRIPE_KEY is not set", "STRIPE_KEY is
// required", "missing env var: STRIPE_KEY". Only an upper-case name is
// taken, as variables are written; the bare form ("X is required")
// needs an underscore too.
var missingEnvLine = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(?:environment variable|env(?:ironment)? ` +
		`var(?:iable)?)s?:?\s+['"` + "`" + `]?([A-Z][A-Z0-9_]{2,})\b` +
		`['"` + "`" + `]?\s*(?:is |are |was )?(?:not set|not defined|` +
		`not found|unset|required|missing|empty|undefined|must be set)`),
	regexp.MustCompile(`(?i)\bmissing (?:required )?(?:environment ` +
		`variable|env(?:ironment)? var(?:iable)?)s?:?\s+['"` + "`" +
		`]?([A-Z][A-Z0-9_]{2,})\b`),
	regexp.MustCompile(`\b([A-Z][A-Z0-9_]{2,}) (?:is|are) (?:not set|` +
		`not defined|undefined|required|missing|empty)\b`),
}

// MissingEnvName is the environment variable a start error line says is
// not set, or "".
func MissingEnvName(line string) string {
	for i, re := range missingEnvLine {
		if m := re.FindStringSubmatch(line); m != nil {
			if i == len(missingEnvLine)-1 && !strings.Contains(m[1], "_") {
				// "TLS is required" names no variable: the bare form
				// has no env context, so the name must look like one.
				continue
			}
			// The (?i) flag also lets the name match lower case; a
			// variable name is upper case.
			if m[1] == strings.ToUpper(m[1]) {
				return m[1]
			}
		}
	}
	return ""
}
