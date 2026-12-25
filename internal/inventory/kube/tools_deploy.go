package kube

import "github.com/abahmed/kwatch/internal/inventory"

// Tools that deploy workloads from a repository. A rollout they made is
// traced to the revision they were deploying (tools_gitops.go).

// argoCD reports an Application's health and its last operation in
// status (ApplicationStatus: health.status, operationState.phase and
// .message); a phase of Failed or Error ended without applying, Running
// and Terminating have not ended. OutOfSync, Progressing, Suspended and
// Missing can be normal and are left out. status.resources lists what
// it applied. It records each sync of an Application in status.history: the
// revision, its source repository and when the deploy started and
// finished.
var argoCD = Tool{
	Name: "Argo CD", Group: "argoproj.io",
	// The official manifests and chart label the application controller
	// app.kubernetes.io/name argocd-application-controller.
	Controllers: []string{"argocd-application-controller"},
	Controls: []inventory.Kind{
		"application", "applicationset", "appproject"},
	Health: []HealthField{
		{Kind: "application", State: []string{"operationState", "phase"},
			Bad:     []string{"Failed", "Error"},
			Message: []string{"operationState", "message"}},
		{Kind: "application", State: []string{"health", "status"},
			Bad:     []string{"Degraded"},
			Message: []string{"health", "message"}},
	},
	Managed: []ResourceList{{Kind: "application",
		List: []string{"resources"}}},
	Deploys: []DeployHistory{{
		Kind: "application", App: "argocd",
		List:     []string{"status", "history"},
		Started:  []string{"deployStartedAt"},
		Finished: []string{"deployedAt"},
		Revision: []string{"revision"},
		Repo:     []string{"source", "repoURL"},
		// A multi-source Application records revisions and sources.
		Revisions: []string{"revisions"},
		Sources:   []string{"sources"},
		Managers: []string{"argocd-controller",
			"argocd-application-controller"},
	}},
}
