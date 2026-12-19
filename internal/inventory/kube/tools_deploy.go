package kube

// Tools that deploy workloads from a repository. A rollout they made is
// traced to the revision they were deploying (tools_gitops.go).

// argoCD records each sync of an Application in status.history: the
// revision, its source repository and when the deploy started and
// finished.
var argoCD = Tool{
	Name: "Argo CD", Group: "argoproj.io",
	// The official manifests and chart label the application controller
	// app.kubernetes.io/name argocd-application-controller.
	Controllers: []string{"argocd-application-controller"},
	Deploys: []DeployHistory{{
		Kind: "application", App: "argocd",
		List:     []string{"status", "history"},
		Started:  []string{"deployStartedAt"},
		Finished: []string{"deployedAt"},
		Revision: []string{"revision"},
		Repo:     []string{"source", "repoURL"},
		Managers: []string{"argocd-controller",
			"argocd-application-controller"},
	}},
}
