package app

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/config"
	inventorykube "github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/kubeclient"
	"github.com/abahmed/kwatch/internal/rbac"
	"github.com/abahmed/kwatch/internal/safego"
)

// Switches of the replica duties (role label, repairs), from the pod's
// environment.
const (
	roleLabelEnv        = "KWATCH_REPLICA_ROLE_LABEL"
	diskReplaceEnv      = "KWATCH_REPLICA_DISK_REPLACE"
	diskReplaceAfterEnv = "KWATCH_REPLICA_DISK_REPLACE_AFTER"
	forceDeleteEnv      = "KWATCH_REPLICA_FORCE_DELETE"
	forceDeleteAfterEnv = "KWATCH_REPLICA_FORCE_DELETE_AFTER"
	defaultDiskAfter    = 10 * time.Minute
	defaultForceAfter   = 5 * time.Minute
	// minRepairAfter keeps a short setting from acting on a pod that is
	// only slow.
	minRepairAfter = time.Minute
	// dutyEvery spaces the leader's passes.
	dutyEvery = 30 * time.Second
)

// dutySettings are the switches of the replica duties.
type dutySettings struct {
	roleLabel   bool
	diskReplace bool
	diskAfter   time.Duration
	forceDelete bool
	forceAfter  time.Duration
}

// dutySettingsFromEnv reads the switches; a value that does not parse
// keeps the default.
func dutySettingsFromEnv() dutySettings {
	return dutySettings{
		roleLabel:   envSwitch(roleLabelEnv, true),
		diskReplace: envSwitch(diskReplaceEnv, true),
		diskAfter:   envAfter(diskReplaceAfterEnv, defaultDiskAfter),
		forceDelete: envSwitch(forceDeleteEnv, false),
		forceAfter:  envAfter(forceDeleteAfterEnv, defaultForceAfter),
	}
}

// repairs reports whether any repair is on.
func (s dutySettings) repairs() bool { return s.diskReplace || s.forceDelete }

// envSwitch reads a switch the way other boolean settings are read
// (true/false, on/off, yes/no, 1/0); a typo is logged and the default
// kept, as for the other replica settings.
func envSwitch(name string, fallback bool) bool {
	text := os.Getenv(name)
	on, set, err := config.ParseEnvBool(name, text)
	if err != nil {
		klog.InfoS("ignoring a setting that is not true or false",
			"component", "replica", "setting", name, "value", text)
		return fallback
	}
	if !set {
		return fallback
	}
	return on
}

func envAfter(name string, fallback time.Duration) time.Duration {
	text := os.Getenv(name)
	if text == "" {
		return fallback
	}
	d, err := time.ParseDuration(text)
	if err != nil || d <= 0 {
		klog.InfoS("ignoring a setting that is not a duration",
			"component", "replica", "setting", name, "value", text)
		return fallback
	}
	return max(d, minRepairAfter)
}

// replicaPermissionChecks are the permissions the audit checks for the
// replica duties of a StatefulSet pod, read from its name and
// environment before the API is asked; none for any other pod.
func replicaPermissionChecks() []inventorykube.Access {
	if !replicaMode() || os.Getenv("KWATCH_STANDBY") != "" {
		return nil
	}
	t := replicaTopology{pod: os.Getenv("POD_NAME"), ordinal: -1}
	t.fromName()
	if t.set == "" {
		return nil
	}
	return rbac.ReplicaChecks(kubeclient.GetNamespace(), t.set,
		dutySettingsFromEnv().repairs())
}

// dutyHealth is where the duties report: the health server.
type dutyHealth interface {
	SetComponentStatus(name, state, reason string, available bool)
	ClearComponentStatus(name string)
}

// reportDuty sets a duty's health: reason "" is running, any other
// reason degraded. Neither changes readiness.
func reportDuty(h dutyHealth, component, reason string) {
	if h == nil {
		return
	}
	if reason == "" {
		h.SetComponentStatus(component, "running", "", true)
		return
	}
	h.SetComponentStatus(component, "degraded", reason, false)
}

// replicaDuties runs one duty of this pod at a time: the leader's loop
// while it leads, or the relabel of a pod that follows again. Starting
// one ends the one before, so a late standby label never lands after
// the leader label.
type replicaDuties struct {
	// life orders start against halt.
	life sync.Mutex
	stop context.CancelFunc
	done chan struct{}
	// passes counts the leader passes made: the loop's progress.
	passes atomic.Int64
	// where is the last placement the leader saw; nil while none.
	where atomic.Pointer[placement]
}

// start runs duty until ctx ends or halt, after halting the one before.
func (d *replicaDuties) start(
	ctx context.Context, name string, duty func(context.Context),
) {
	d.life.Lock()
	defer d.life.Unlock()
	d.haltLocked()
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	d.stop, d.done = cancel, done
	safego.Go(name, func() {
		defer close(done)
		duty(ctx)
	})
}

// halt ends the running duty and waits for it; nothing runs after.
func (d *replicaDuties) halt() {
	d.life.Lock()
	defer d.life.Unlock()
	d.haltLocked()
}

func (d *replicaDuties) haltLocked() {
	if d.stop == nil {
		return
	}
	d.stop()
	<-d.done
	d.stop, d.done = nil, nil
}

// placement is the last placement the leader saw, nil while none.
func (d *replicaDuties) placement() *placement {
	return d.where.Load()
}
