package app

import (
	"os"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
)

// baseIncidentConfig is the lifecycle configuration every edition
// shares: which kinds and objects kwatch can verify and whose watch
// still gets through, and kwatch's own namespace and Deployment (the
// chart's POD_NAMESPACE and POD_NAME), so its own volume wait at start
// stays quiet.
func (p *pipelineBuild) baseIncidentConfig() incident.Config {
	return incident.Config{
		Verifiable: func(kind inventory.Kind) bool {
			return observableKind(p.currentSource(), kind)
		},
		VerifiableObject: func(id inventory.EntityID) bool {
			return observableObject(p.currentSource(), id)
		},
		Watching: func(id inventory.EntityID) bool {
			return p.detectors != nil && p.detectors.Watching(id)
		},
		Remember: incidentRemember(
			p.deps.runtime.Lifecycle().State()),
		OwnNamespace: envOrKwatch("POD_NAMESPACE"),
		OwnWorkload:  incident.OwnWorkloadOf(os.Getenv("POD_NAME")),
	}
}

// currentSource answers whether kinds and objects are observable now:
// listed, and kept up to date by a watch that gets through (see
// kube.Source.Current). The incident lifecycle reads it, not Verifiable,
// so a cache that stopped moving is never taken for the cluster's state.
type currentSource interface {
	Current(kind inventory.Kind) bool
	CurrentObject(id inventory.EntityID) bool
}

// currentSource is nil, as an interface, until the typed source exists.
func (p *pipelineBuild) currentSource() currentSource {
	if p.source == nil {
		return nil
	}
	return p.source
}

// observableKind is whether kind can be relied on; true before the
// source exists, as nothing has been evaluated then.
func observableKind(src currentSource, kind inventory.Kind) bool {
	return src == nil || src.Current(kind)
}

// observableObject is observableKind for one object.
func observableObject(src currentSource, id inventory.EntityID) bool {
	return src == nil || src.CurrentObject(id)
}
