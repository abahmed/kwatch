package detectors

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// missingEnvEvidence links a start error that names a missing
// environment variable to the pod template of the workload the
// container belongs to: when the template does not declare the
// variable, it says so. A template that takes an envFrom source, or one
// that declares the name, says nothing: the variable may come from
// there.
func missingEnvEvidence(
	ctx detection.Context, e inventory.Entity,
) []detection.Evidence {
	line := text(e, kube.AttrLastMessage)
	if line == "" {
		line = text(e, kube.AttrLastErrorLine)
	}
	name := kube.MissingEnvName(line)
	if name == "" || ctx.Model == nil {
		return nil
	}
	workload, ok := workloadOfContainer(ctx, e)
	if !ok {
		return nil
	}
	if declared, known := kube.TemplateDeclaresEnv(ctx.Model, workload,
		name); declared || !known {
		return nil
	}
	return []detection.Evidence{{Label: detection.EvidenceMissingEnv,
		Value: name + " is not in the env of " + strings.ToLower(
			string(workload.Kind)) + "/" + workload.Name}}
}
