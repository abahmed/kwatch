package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/storage"
)

func openTestStore(t *testing.T) *storage.Store {
	t.Helper()
	s, err := storage.Open(filepath.Join(t.TempDir(), "state.db"),
		storage.Options{Now: func() time.Time {
			return time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
		}})
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	_, err = s.Claim()
	require.NoError(t, err)
	return s
}

func TestClusterIDFromUIDIsVersion4UUID(t *testing.T) {
	id := clusterIDFromUID("x")

	require.Len(t, id, 36)
	require.Equal(t, byte('4'), id[14])
	require.NotEqual(t, id, clusterIDFromUID("y"))
}

func TestDiskStateInitializationLifecycle(t *testing.T) {
	ctx := context.Background()
	disk := diskState{store: openTestStore(t)}

	first, err := disk.IsFirstRun(ctx)
	require.NoError(t, err)
	require.True(t, first)
	version, err := disk.GetStoredVersion(ctx)
	require.NoError(t, err)
	require.Empty(t, version)

	require.NoError(t, disk.MarkAsInitialized(ctx, "v1.2.3"))

	first, err = disk.IsFirstRun(ctx)
	require.NoError(t, err)
	require.False(t, first)
	version, _ = disk.GetStoredVersion(ctx)
	require.Equal(t, "v1.2.3", version)
}

func TestDiskStateLastSeenTimestamp(t *testing.T) {
	ctx := context.Background()
	disk := diskState{store: openTestStore(t)}
	at := time.Date(2026, 9, 29, 8, 0, 0, 0, time.UTC)

	zero, err := disk.GetLastSeen(ctx)
	require.NoError(t, err)
	require.True(t, zero.IsZero())
	require.NoError(t, disk.SetLastSeen(ctx, at))

	seen, _ := disk.GetLastSeen(ctx)
	require.True(t, seen.Equal(at))
}

func TestDiskStateRuntimeSessionRoundTrips(t *testing.T) {
	ctx := context.Background()
	disk := diskState{store: openTestStore(t)}

	empty, err := disk.GetRuntimeSession(ctx)
	require.NoError(t, err)
	require.Empty(t, empty.PodName)
	require.NoError(t, disk.SaveRuntimeSession(ctx,
		runtimeSession{PodName: "kwatch-0", NodeName: "n1"}))

	got, err := disk.GetRuntimeSession(ctx)
	require.NoError(t, err)
	require.Equal(t, "kwatch-0", got.PodName)
	require.Equal(t, "n1", got.NodeName)
}

func TestDiskStateStartupAnnouncementClaimsOncePerKey(t *testing.T) {
	ctx := context.Background()
	disk := diskState{store: openTestStore(t)}

	first, err := disk.ClaimStartupAnnouncement(ctx, "a")
	require.NoError(t, err)
	repeat, _ := disk.ClaimStartupAnnouncement(ctx, "a")
	next, _ := disk.ClaimStartupAnnouncement(ctx, "b")

	require.True(t, first)
	require.False(t, repeat, "a quick restart must not repeat the message")
	require.True(t, next)
}

func TestDiskStateNotifiedVersionRoundTrips(t *testing.T) {
	ctx := context.Background()
	disk := diskState{store: openTestStore(t)}

	require.Empty(t, disk.GetNotifiedVersion(ctx))
	require.NoError(t, disk.SetNotifiedVersion(ctx, "v9"))

	require.Equal(t, "v9", disk.GetNotifiedVersion(ctx))
}

func TestDiskStateReportsWriteFailuresAfterClose(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	disk := diskState{store: s}
	require.NoError(t, s.Close())

	require.Error(t, disk.MarkAsInitialized(ctx, "v"))
	require.Error(t, disk.SetLastSeen(ctx, time.Now()))
	_, err := disk.ClaimStartupAnnouncement(ctx, "k")
	require.Error(t, err)
	_, err = disk.IsFirstRun(ctx)
	require.Error(t, err)
}
