package inventory

import "time"

// Change is one meaningful modification of an entity: a spec edit, an
// image or data change, a scale, a taint. Status updates and resyncs are
// never changes; sources decide what is meaningful.
type Change struct {
	Entity EntityID
	// At is when the change happened, from the API server when the
	// source knows it (the writer's managed-fields time or the creation
	// time), otherwise when kwatch received it.
	At time.Time
	// Observed is when kwatch received the change. It is zero for
	// changes recorded before it existed; read ReceivedAt instead.
	Observed time.Time `json:",omitempty"`
	// Actor is the field manager of the latest spec write, such as
	// "kubectl-client-side-apply" or "argocd-controller".
	Actor string
	// App names the GitOps application or release that owns the object,
	// such as "argocd/shop" or "helm/api". Empty when none is known.
	App string `json:",omitempty"`
	// Revision is the object's revision after the change: a Deployment
	// revision, a controller revision, a generation or a data hash.
	Revision string
	// Was is the data hash before the edit, for an object whose Revision
	// is one: an edit back to it is seen without keeping a value.
	Was string `json:",omitempty"`
	// Cause is the kubernetes.io/change-cause annotation after the
	// change, when the person or tool that made it recorded one:
	// "bump api to 2.4 for the service-b fix". Empty when unset.
	Cause string `json:",omitempty"`
	// Repo and Commit are the source repository (an https address) and
	// the commit SHA or tag a CI or GitOps tool recorded on the object
	// (org.opencontainers.image.source and .revision annotations).
	// Each is empty when unset or not valid.
	Repo   string `json:",omitempty"`
	Commit string `json:",omitempty"`
	// Previous is the commit or tag the GitOps application deployed
	// before Commit, from the tool's own history; empty when none is
	// recorded or Commit was recorded on the object itself.
	Previous string `json:",omitempty"`
	Created  bool
	Deleted  bool
	Fields   []FieldChange
}

// ReceivedAt is when kwatch received the change, falling back to At for
// changes without a receive time.
func (c Change) ReceivedAt() time.Time {
	if c.Observed.IsZero() {
		return c.At
	}
	return c.Observed
}

// FieldChange is one changed path. Before and After are already redacted
// by the source; secret values are represented by hashes.
type FieldChange struct {
	Path   string
	Before string
	After  string
}
