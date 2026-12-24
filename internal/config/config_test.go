package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.yaml")
	want := Defaults()
	want.Path = path
	want.RefreshMillis = 2000
	want.Theme = "dark"
	want.Dashboard = []string{"memory", "cpu"}
	if err := Save(want.Normalize()); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.RefreshInterval != 2*time.Second || got.Theme != "dark" || len(got.Dashboard) != 2 || got.Dashboard[0] != "memory" {
		t.Fatalf("unexpected settings: %+v", got)
	}
}

func TestNormalizeReplacesInvalidValues(t *testing.T) {
	s := Settings{RefreshMillis: 1, Theme: "neon", Dashboard: []string{"cpu", "cpu", "nope"}, WatchFolders: []string{"relative"}, Rules: map[string]Rule{"disk": {Enabled: true, Threshold: 900}}}.Normalize()
	if s.RefreshInterval != 500*time.Millisecond || s.Theme != "system" || len(s.Dashboard) != 1 || len(s.WatchFolders) != 0 || s.Rules["disk"].Threshold != 90 || !s.Rules["port"].Enabled {
		t.Fatalf("unexpected settings: %+v", s)
	}
}

func TestLoadRejectsBadFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("refresh_interval: -1s"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(path); err == nil || got.RefreshInterval != time.Second {
		t.Fatalf("Load() = %v, %v; want defaults and an error", got.RefreshInterval, err)
	}
}
