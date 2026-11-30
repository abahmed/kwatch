package config

import "testing"

func TestWatchConfigMapsDefaultsOn(t *testing.T) {
	cfg := loadConfigText(t, "app:\n  clusterName: dev\n")
	if !cfg.Watch.ConfigMaps ||
		!cfg.Runtime.Application().WatchConfigMaps {
		t.Fatal("ConfigMaps are watched by default")
	}
}

func TestWatchConfigMapsCanBeTurnedOff(t *testing.T) {
	cfg := loadConfigText(t, "watch:\n  configmaps: false\n")
	if cfg.Runtime.Application().WatchConfigMaps {
		t.Fatal("watch.configmaps: false must reach the runtime snapshot")
	}
	if !cfg.Runtime.Application().WatchSecrets {
		t.Fatal("turning ConfigMaps off must leave Secrets alone")
	}
}

func TestWatchConfigMapsEnvironmentOnlyTurnsOff(t *testing.T) {
	t.Setenv(watchConfigMapsEnv, "false")
	cfg := loadConfigText(t, "watch:\n  configmaps: true\n")
	if cfg.Runtime.Application().WatchConfigMaps {
		t.Fatal("KWATCH_WATCH_CONFIGMAPS=false must win")
	}

	t.Setenv(watchConfigMapsEnv, "true")
	cfg = loadConfigText(t, "watch:\n  configmaps: false\n")
	if cfg.Runtime.Application().WatchConfigMaps {
		t.Fatal("the environment never turns ConfigMaps back on")
	}
}

func TestWatchConfigMapsInvalidEnvironmentTurnsOff(t *testing.T) {
	t.Setenv(watchConfigMapsEnv, "maybe")
	cfg := loadConfigText(t, "app:\n  clusterName: dev\n")
	if cfg.Runtime.Application().WatchConfigMaps {
		t.Fatal("a value that does not parse must not watch ConfigMaps")
	}
}
