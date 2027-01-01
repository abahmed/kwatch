package kube

import (
	"archive/zip"
	"go/build"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Every zone of Go's zone data whose clocks change from 2025 to 2045
// changes them like one zone of clockChangeZoneNames, and no two listed
// zones change them alike.
func TestClockChangeZonesCoverTheZoneData(t *testing.T) {
	zones := goZoneData(t)
	listed := map[string]string{}
	for _, name := range strings.Fields(clockChangeZoneNames) {
		zone, ok := zones[name]
		require.True(t, ok, "%s is not in the zone data", name)
		changes := clockChanges(zone)
		require.NotEmpty(t, changes, "%s never changes its clocks", name)
		if twin, ok := listed[changes]; ok {
			t.Errorf("%s changes its clocks like %s", name, twin)
		}
		listed[changes] = name
	}
	for name, zone := range zones {
		changes := clockChanges(zone)
		if _, ok := listed[changes]; changes != "" && !ok {
			t.Errorf("%s changes its clocks like no listed zone", name)
		}
	}
}

// clockChanges describes how a zone's clocks change from 2025 to 2045:
// its offset at the start, then the instant and new offset of each
// change. It is empty for a zone whose clocks do not change.
func clockChanges(zone *time.Location) string {
	from := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2046, 1, 1, 0, 0, 0, 0, time.UTC)
	var changes strings.Builder
	for at := from.In(zone); ; {
		_, end := at.ZoneBounds()
		if end.IsZero() || end.After(to) || !end.After(at) {
			break
		}
		_, before := at.Zone()
		at = end.In(zone)
		if _, offset := at.Zone(); offset != before {
			changes.WriteString(" " + strconv.FormatInt(end.Unix(), 10) +
				"=" + strconv.Itoa(offset))
		}
	}
	if changes.Len() == 0 {
		return ""
	}
	_, offset := from.In(zone).Zone()
	return strconv.Itoa(offset) + changes.String()
}

// goZoneData loads every zone of the zone data Go ships, which
// time/tzdata embeds in kwatch, or skips the test.
func goZoneData(t *testing.T) map[string]*time.Location {
	t.Helper()
	archive, err := zip.OpenReader(filepath.Join(
		build.Default.GOROOT, "lib", "time", "zoneinfo.zip"))
	if err != nil {
		t.Skip("no zone data: ", err)
	}
	defer func() { _ = archive.Close() }()
	zones := map[string]*time.Location{}
	for _, file := range archive.File {
		data, err := readZoneFile(file)
		require.NoError(t, err, file.Name)
		zone, err := time.LoadLocationFromTZData(file.Name, data)
		if err == nil {
			zones[file.Name] = zone
		}
	}
	return zones
}

func readZoneFile(file *zip.File) ([]byte, error) {
	r, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(r)
}
