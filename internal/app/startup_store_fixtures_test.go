package app

import (
	"context"
	"time"
)

// memoryState is an in-memory startupStateStore for tests.
type memoryState struct {
	initialized bool
	version     string
	lastSeen    time.Time
	session     runtimeSession
	announced   string
}

func (m *memoryState) IsFirstRun(context.Context) (bool, error) {
	return !m.initialized, nil
}

func (m *memoryState) GetStoredVersion(context.Context) (string, error) {
	return m.version, nil
}

func (m *memoryState) MarkAsInitialized(
	_ context.Context, version string,
) error {
	m.version, m.initialized = version, true
	return nil
}

func (m *memoryState) GetLastSeen(context.Context) (time.Time, error) {
	return m.lastSeen, nil
}

func (m *memoryState) SetLastSeen(_ context.Context, at time.Time) error {
	m.lastSeen = at
	return nil
}

func (m *memoryState) GetRuntimeSession(
	context.Context,
) (runtimeSession, error) {
	return m.session, nil
}

func (m *memoryState) SaveRuntimeSession(
	_ context.Context, s runtimeSession,
) error {
	m.session = s
	return nil
}

func (m *memoryState) ClaimStartupAnnouncement(
	_ context.Context, key string,
) (bool, error) {
	if m.announced == key {
		return false, nil
	}
	m.announced = key
	return true, nil
}
