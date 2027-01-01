package kube

import (
	"strings"
	"sync"
	"time"
)

// clockChangeZoneNames holds one zone for each way clocks change in the
// tz database (2026c): every zone whose clocks change from 2025 to 2045
// changes them at the same instants, to the same offsets, as one of
// these. A zone whose clocks do not change has a fixed offset, which
// zonelessRuns tries anyway.
const clockChangeZoneNames = "" +
	"Africa/Cairo Africa/Casablanca America/Adak America/Anchorage " +
	"America/Chicago America/Denver America/Edmonton America/Halifax " +
	"America/Havana America/Los_Angeles America/Miquelon " +
	"America/New_York America/Nuuk America/Santiago " +
	"America/St_Johns America/Vancouver Antarctica/Troll Asia/Beirut " +
	"Asia/Gaza Asia/Jerusalem Atlantic/Azores Australia/Adelaide " +
	"Australia/Lord_Howe Australia/Sydney Europe/Athens Europe/Berlin " +
	"Europe/London Pacific/Auckland Pacific/Chatham Pacific/Easter " +
	"Pacific/Norfolk"

// clockChangeZones loads the zones of clockChangeZoneNames once. A zone
// the zone data lacks is left out.
var clockChangeZones = sync.OnceValue(func() []*time.Location {
	var out []*time.Location
	for _, name := range strings.Fields(clockChangeZoneNames) {
		if zone, err := time.LoadLocation(name); err == nil {
			out = append(out, zone)
		}
	}
	return out
})
