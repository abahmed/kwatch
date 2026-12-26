package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"k8s.io/client-go/kubernetes"

	"github.com/abahmed/kwatch/internal/storage"
)

// State keys in the store's state bucket.
const (
	stateInitialized    = "initialized"
	stateVersion        = "version"
	stateLastSeen       = "last.seen"
	stateSession        = "runtime.session"
	stateAnnouncement   = "startup.announcement"
	stateNotifiedUpdate = "upgrade.notified.version"
)

// diskState keeps kwatch's lifecycle values in the state file. It serves
// startup and the upgrade check.
type diskState struct {
	store  *storage.Store
	client kubernetes.Interface
}

// get decodes the state value under key into out.
func (d diskState) get(key string, out any) (bool, error) {
	return getRaw(storage.StateValues[json.RawMessage](d.store), key, out)
}

func (d diskState) put(key string, value any) error {
	return putRaw(storage.StateValues[json.RawMessage](d.store), key, value)
}

// getRaw decodes the value under key into out. A value that does not
// decode into out reads as absent, like a corrupt record.
func getRaw(
	values storage.Keyed[json.RawMessage], key string, out any,
) (bool, error) {
	raw, found, err := values.Get(key)
	if err != nil || !found {
		return false, err
	}
	if json.Unmarshal(raw, out) != nil {
		return false, nil
	}
	return true, nil
}

func putRaw(
	values storage.Keyed[json.RawMessage], key string, value any,
) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return values.Put(key, raw)
}

// clusterIDFromUID is the license's cluster ID: a salted SHA-256 of uid
// as a version 4 UUID. The UID itself never leaves the cluster. Changing
// this salt would rebind every license.
func clusterIDFromUID(uid string) string {
	return uuidFromUID("kwatch-cluster-id:", uid)
}

func uuidFromUID(salt, uid string) string {
	sum := sha256.Sum256([]byte(salt + uid))
	id, _ := uuid.FromBytes(sum[:16])
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	return id.String()
}

// IsFirstRun implements startupStateStore.
func (d diskState) IsFirstRun(context.Context) (bool, error) {
	var done bool
	found, err := d.get(stateInitialized, &done)
	return !found || !done, err
}

// GetStoredVersion implements startupStateStore.
func (d diskState) GetStoredVersion(context.Context) (string, error) {
	var version string
	_, err := d.get(stateVersion, &version)
	return version, err
}

// MarkAsInitialized implements startupStateStore.
func (d diskState) MarkAsInitialized(
	_ context.Context, version string,
) error {
	if err := d.put(stateVersion, version); err != nil {
		return err
	}
	return d.put(stateInitialized, true)
}

// GetLastSeen implements startupStateStore.
func (d diskState) GetLastSeen(context.Context) (time.Time, error) {
	var at time.Time
	_, err := d.get(stateLastSeen, &at)
	return at, err
}

// SetLastSeen implements startupStateStore.
func (d diskState) SetLastSeen(_ context.Context, at time.Time) error {
	return d.put(stateLastSeen, at)
}

// GetRuntimeSession lets startup explain how the previous session ended.
func (d diskState) GetRuntimeSession(
	context.Context,
) (runtimeSession, error) {
	var session runtimeSession
	_, err := d.get(stateSession, &session)
	return session, err
}

// SaveRuntimeSession records the current session.
func (d diskState) SaveRuntimeSession(
	_ context.Context, session runtimeSession,
) error {
	return d.put(stateSession, session)
}

// ClaimStartupAnnouncement returns true once per announcement key, so a
// quick restart does not repeat the startup message.
func (d diskState) ClaimStartupAnnouncement(
	_ context.Context, key string,
) (bool, error) {
	var last string
	if _, err := d.get(stateAnnouncement, &last); err != nil {
		return false, err
	}
	if last == key {
		return false, nil
	}
	return true, d.put(stateAnnouncement, key)
}

// GetNotifiedVersion implements the upgrader's version tracker.
func (d diskState) GetNotifiedVersion(context.Context) string {
	var version string
	_, _ = d.get(stateNotifiedUpdate, &version)
	return version
}

// SetNotifiedVersion implements the upgrader's version tracker.
func (d diskState) SetNotifiedVersion(
	_ context.Context, version string,
) error {
	return d.put(stateNotifiedUpdate, version)
}
