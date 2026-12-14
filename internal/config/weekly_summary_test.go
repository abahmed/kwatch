package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWeeklySummaryIsOffByDefault(t *testing.T) {
	w := DefaultConfig().WeeklySummary
	assert.False(t, w.Enabled)
	assert.Equal(t, "monday", w.Day)
	assert.Equal(t, 9, w.Hour)
	assert.Equal(t, "UTC", w.Timezone)
}

func TestValidateWeeklySummary(t *testing.T) {
	alert := map[string]map[string]interface{}{"slack": {}, "email": {}}
	cases := map[string]struct {
		w    WeeklySummary
		want string
	}{
		"off is not checked": {WeeklySummary{Day: "noday", Hour: 99}, ""},
		"valid": {WeeklySummary{Enabled: true, Day: "friday", Hour: 0,
			Timezone: "Europe/Berlin", Channel: "slack"}, ""},
		"bad day": {WeeklySummary{Enabled: true, Day: "someday"},
			"weeklySummary.day"},
		"bad hour": {WeeklySummary{Enabled: true, Day: "monday",
			Hour: 24}, "weeklySummary.hour"},
		"bad zone": {WeeklySummary{Enabled: true, Day: "monday",
			Timezone: "Mars/Base"}, "weeklySummary.timezone"},
		"paging channel is rejected": {WeeklySummary{
			Enabled: true, Day: "monday", Channel: "pagerduty"},
			"pages a person"},
		"unknown channel lists valid names": {WeeklySummary{
			Enabled: true, Day: "monday", Channel: "teams"},
			"configured: email, slack"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			errs := validateWeeklySummary(&Config{Alert: alert,
				WeeklySummary: tc.w})
			if tc.want == "" {
				assert.Empty(t, errs)
				return
			}
			if assert.Len(t, errs, 1) {
				assert.Contains(t, errs[0].Error(), tc.want)
			}
		})
	}
}
