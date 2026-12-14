package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/provider/catalog"
)

// Weekly summary defaults.
const (
	DefaultWeeklySummaryDay      = "monday"
	DefaultWeeklySummaryHour     = 9
	DefaultWeeklySummaryTimezone = "UTC"
)

// WeeklySummary configures the weekly summary: one short message a week
// to one alert channel. It is off unless enabled.
type WeeklySummary struct {
	// Enabled sends the summary.
	Enabled bool `yaml:"enabled"`
	// Day is the day of the week to send, in Timezone.
	Day string `yaml:"day"`
	// Hour is the hour of that day to send, 0 to 23, in Timezone.
	Hour int `yaml:"hour"`
	// Timezone is the IANA zone Day and Hour are read in. Times inside
	// the message stay UTC.
	Timezone string `yaml:"timezone"`
	// Channel names the one alert provider that gets it. Empty means the
	// first configured provider.
	Channel string `yaml:"channel"`
}

// Weekday is the configured day as a time.Weekday.
func (w WeeklySummary) Weekday() time.Weekday {
	if d, ok := parseWeekday(w.Day); ok {
		return d
	}
	return time.Monday
}

// Location is the configured zone, UTC when it is empty or unknown.
func (w WeeklySummary) Location() *time.Location {
	name := strings.TrimSpace(w.Timezone)
	if name == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

func parseWeekday(day string) (time.Weekday, bool) {
	day = strings.ToLower(strings.TrimSpace(day))
	for d := time.Sunday; d <= time.Saturday; d++ {
		if strings.ToLower(d.String()) == day {
			return d, true
		}
	}
	return time.Monday, day == ""
}

// validateWeeklySummary rejects settings that would send at no time or
// to no channel. A disabled summary is not checked.
func validateWeeklySummary(cfg *Config) []error {
	w := cfg.WeeklySummary
	if !w.Enabled {
		return nil
	}
	var errs []error
	if _, ok := parseWeekday(w.Day); !ok {
		errs = append(errs, fmt.Errorf(
			"weeklySummary.day %q is not a day of the week "+
				"(monday to sunday)", w.Day))
	}
	if w.Hour < 0 || w.Hour > 23 {
		errs = append(errs, fmt.Errorf(
			"weeklySummary.hour %d must be between 0 and 23", w.Hour))
	}
	if zone := strings.TrimSpace(w.Timezone); zone != "" {
		if _, err := time.LoadLocation(zone); err != nil {
			errs = append(errs, fmt.Errorf(
				"weeklySummary.timezone %q is not an IANA zone", zone))
		}
	}
	if catalog.PagesPerson(w.Channel) {
		errs = append(errs, fmt.Errorf(
			"weeklySummary.channel %q pages a person and takes no plain "+
				"messages; name a chat or mail provider", w.Channel))
	} else if w.Channel != "" {
		if _, ok := cfg.Alert[w.Channel]; !ok {
			errs = append(errs, fmt.Errorf(
				"weeklySummary.channel names %q, which is not a "+
					"configured alert provider (configured: %s)",
				w.Channel, configuredProviders(cfg)))
		}
	}
	return errs
}
