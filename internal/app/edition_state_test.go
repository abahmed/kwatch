package app

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/feature"
	"github.com/abahmed/kwatch/internal/license"
	"github.com/abahmed/kwatch/internal/license/licensetest"
	"github.com/abahmed/kwatch/internal/storage"
)

var stateNow = time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

// stateLeasePub and stateLeasePriv sign the leases these tests cache;
// the edition check trusts stateLeasePub as the vendor key in tests.
var stateLeasePub, stateLeasePriv = func() (ed25519.PublicKey,
	ed25519.PrivateKey) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	return pub, priv
}()

func init() {
	cachedLeaseVerifier = func() *license.Verifier {
		return license.NewVerifier(
			map[string]ed25519.PublicKey{"v1": stateLeasePub})
	}
}

// stateFileWith writes a state file as the leader leaves it: the edition
// the last session ran and the cached lease (empty for none).
func stateFileWith(
	t *testing.T, edition feature.Edition, exp time.Time,
) string {
	t.Helper()
	return stateFileWithOptions(t, edition, exp, storage.Options{})
}

// stateFileWithOptions is stateFileWith for a file opened with options,
// such as an encrypted one.
func stateFileWithOptions(
	t *testing.T, edition feature.Edition, exp time.Time,
	options storage.Options,
) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.db")
	options.Now = func() time.Time { return stateNow }
	store, err := storage.Open(path, options)
	require.NoError(t, err)
	_, err = store.Claim()
	require.NoError(t, err)
	disk := diskState{store: store}
	require.NoError(t, disk.put(stateEditionLast,
		editionRecord{Edition: string(edition)}))
	if !exp.IsZero() {
		lease := licensetest.SignLease(license.Lease{
			KID: "v1", LID: "lic_x", Plan: license.PlanPro,
			Nbf: stateNow.Add(-time.Hour).Unix(), Exp: exp.Unix(),
		}, stateLeasePriv)
		require.NoError(t, boltLeaseStore{disk: disk}.SaveLease(
			lease, license.ClockGuard{}))
	}
	require.NoError(t, store.Close())
	return path
}

// replay-export and version --json run apart from the leader, so they
// read its edition from the state file.
func TestEffectiveEntitlementsReadTheLeadersProEdition(t *testing.T) {
	path := stateFileWith(t, feature.ProEdition, stateNow.Add(48*time.Hour))

	got := EffectiveEntitlements(path, stateNow)

	require.Equal(t, feature.ProEdition, got.Edition())
	require.True(t, got.Has(FlightRecorder))
}

func TestEffectiveEntitlementsAreCommunityPastTheLeaseGrace(t *testing.T) {
	past := stateNow.Add(-license.Grace - time.Hour)
	path := stateFileWith(t, feature.ProEdition, past)

	require.Equal(t, feature.CommunityEdition,
		EffectiveEntitlements(path, stateNow).Edition())
}

func TestEffectiveEntitlementsKeepGraceAfterTheLeaseExpires(t *testing.T) {
	path := stateFileWith(t, feature.ProEdition, stateNow.Add(-time.Hour))

	require.Equal(t, feature.ProEdition,
		EffectiveEntitlements(path, stateNow).Edition())
}

func TestEffectiveEntitlementsAreCommunityForACommunityLeader(t *testing.T) {
	path := stateFileWith(t, feature.CommunityEdition, stateNow.Add(48*time.Hour))

	require.Equal(t, feature.CommunityEdition,
		EffectiveEntitlements(path, stateNow).Edition())
}

func TestEffectiveEntitlementsAreCommunityWithoutALease(t *testing.T) {
	path := stateFileWith(t, feature.ProEdition, time.Time{})

	require.Equal(t, feature.CommunityEdition,
		EffectiveEntitlements(path, stateNow).Edition())
}

func TestEffectiveEntitlementsFailClosed(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "none.db")
	junk := filepath.Join(dir, "junk.db")
	require.NoError(t, os.WriteFile(junk, []byte("not a state file"), 0o600))

	for name, path := range map[string]string{
		"missing": missing, "unreadable": junk,
	} {
		require.Equal(t, feature.CommunityEdition,
			EffectiveEntitlements(path, stateNow).Edition(), name)
	}
}

func TestEffectiveEntitlementsLeaveTheStateFileAndDirectoryAlone(t *testing.T) {
	path := stateFileWith(t, feature.ProEdition, stateNow.Add(48*time.Hour))
	before, err := os.ReadFile(path)
	require.NoError(t, err)

	EffectiveEntitlements(path, stateNow)

	after, err := os.ReadFile(path)
	require.NoError(t, err)
	require.True(t, string(before) == string(after),
		"the file is read, not written")
	entries, err := os.ReadDir(filepath.Dir(path))
	require.NoError(t, err)
	require.Len(t, entries, 1, "the temporary copy is removed")
}

// The first generation starts with the edition the last session ran
// while its lease holds, so a Pro start builds once; past the grace, a
// Community leader, no lease or no file at all start as Community and
// the license session settles the edition as before.
func TestStartEntitlementsFollowTheLastSession(t *testing.T) {
	for name, tc := range map[string]struct {
		edition feature.Edition
		exp     time.Time
		want    feature.Edition
	}{
		"pro in its lease": {feature.ProEdition,
			stateNow.Add(24 * time.Hour), feature.ProEdition},
		"pro past its grace": {feature.ProEdition,
			stateNow.Add(-90 * 24 * time.Hour), feature.CommunityEdition},
		"community leader": {feature.CommunityEdition,
			stateNow.Add(24 * time.Hour), feature.CommunityEdition},
		"no lease": {feature.ProEdition, time.Time{},
			feature.CommunityEdition},
	} {
		t.Run(name, func(t *testing.T) {
			path := stateFileWith(t, tc.edition, tc.exp)
			require.Equal(t, tc.want,
				StartEntitlements(path, stateNow).Edition())
			// Opened in place and closed: the file is not left
			// locked for the generation that claims it.
			store, err := storage.Open(path, storage.Options{
				Now: func() time.Time { return stateNow }})
			require.NoError(t, err)
			require.NoError(t, store.Close())
		})
	}
	missing := filepath.Join(t.TempDir(), "state.db")
	require.Equal(t, feature.CommunityEdition,
		StartEntitlements(missing, stateNow).Edition())
	_, err := os.Stat(missing)
	require.True(t, os.IsNotExist(err), "a missing file is not created")
}

// A state file whose lease another key signed (one edited by hand) does
// not start or unlock Pro, whatever its edition record says.
func TestEditedStateFileDoesNotUnlockPro(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	store, err := storage.Open(path, storage.Options{
		Now: func() time.Time { return stateNow }})
	require.NoError(t, err)
	_, err = store.Claim()
	require.NoError(t, err)
	disk := diskState{store: store}
	require.NoError(t, disk.put(stateEditionLast,
		editionRecord{Edition: string(feature.ProEdition)}))
	_, other, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	forged := licensetest.SignLease(license.Lease{KID: "v1", LID: "lic_x",
		Plan: license.PlanPro, Nbf: stateNow.Add(-time.Hour).Unix(),
		Exp: stateNow.Add(1000 * 24 * time.Hour).Unix()}, other)
	require.NoError(t, boltLeaseStore{disk: disk}.SaveLease(
		forged, license.ClockGuard{}))
	require.NoError(t, store.Close())

	require.False(t, fileRunsPro(path, stateNow))
}

// A file that is not a state file reads as not Pro, whether the open
// fails or a read panics on it: the peek skips the page check.
func TestFileRunsProReadsAGarbageFileAsNotPro(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	require.NoError(t, os.WriteFile(path, make([]byte, 64<<10), 0o600))

	require.NotPanics(t, func() {
		require.False(t, fileRunsPro(path, stateNow))
	})
}
