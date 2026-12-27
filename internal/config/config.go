// Package config loads, validates and saves user settings.
package config

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"go.yaml.in/yaml/v3"
)

// Rule decides when a kind of event is recorded and whether it notifies.
type Rule struct {
	Enabled bool `yaml:"enabled" json:"enabled"`
	Notify  bool `yaml:"notify" json:"notify"`
	// Threshold is a percentage. Rules without a limit ignore it.
	Threshold int `yaml:"threshold,omitempty" json:"threshold"`
	// Critical is the percentage at which a warning becomes critical.
	Critical int `yaml:"critical,omitempty" json:"critical"`
	// Seconds is how long the threshold must be exceeded.
	Seconds int `yaml:"seconds,omitempty" json:"seconds"`
}

type Settings struct {
	RefreshInterval time.Duration `yaml:"refresh_interval" json:"-"`
	RefreshMillis   int64         `yaml:"-" json:"refreshMillis"`
	Theme           string        `yaml:"theme" json:"theme"`
	Accent          string        `yaml:"accent" json:"accent"`
	Density         string        `yaml:"density" json:"density"`
	Units           string        `yaml:"units" json:"units"`
	Notifications   bool          `yaml:"notifications" json:"notifications"`
	ResolveHosts    bool          `yaml:"resolve_hosts" json:"resolveHosts"`
	CloseToTray     bool          `yaml:"close_to_tray" json:"closeToTray"`
	// Notifications from the hub that the app is connected to, if any.
	HubRequests bool `yaml:"hub_requests" json:"hubRequests"`
	HubAlerts   bool `yaml:"hub_alerts" json:"hubAlerts"`
	// HubFirst shows the hub at every start.
	HubFirst     bool            `yaml:"hub_first" json:"hubFirst"`
	Dashboard    []string        `yaml:"dashboard" json:"dashboard"`
	WatchFolders []string        `yaml:"watch_folders" json:"watchFolders"`
	Rules        map[string]Rule `yaml:"rules" json:"rules"`
	Path         string          `yaml:"-" json:"path"`
}

// Cards lists every dashboard card in its default order.
var Cards = []string{"cpu", "memory", "network", "disk", "cores", "volumes", "gpu", "sensors", "battery", "top", "health", "containers"}

func Defaults() Settings {
	return Settings{
		RefreshInterval: time.Second,
		RefreshMillis:   1000,
		Theme:           "system",
		Accent:          "teal",
		Density:         "comfortable",
		Units:           "binary",
		Notifications:   true,
		HubRequests:     true,
		HubAlerts:       true,
		Dashboard:       slices.Clone(Cards),
		WatchFolders:    []string{},
		Rules: map[string]Rule{
			"process":  {Enabled: true},
			"high_cpu": {Enabled: true, Notify: true, Threshold: 90, Critical: 98, Seconds: 60},
			"high_mem": {Enabled: true, Notify: true, Threshold: 90, Critical: 97, Seconds: 30},
			"disk":     {Enabled: true, Notify: true, Threshold: 90, Critical: 97},
			"battery":  {Enabled: true, Notify: true, Threshold: 20, Critical: 10},
			"network":  {Enabled: true},
			"port":     {Enabled: true},
			"drive":    {Enabled: true},
			"power":    {Enabled: true},
			"folder":   {Enabled: true, Notify: true, Threshold: 20},
			"service":  {Enabled: true},
			"system":   {Enabled: true},
			"device":   {Enabled: true},
			"session":  {Enabled: true},
			"app":      {Enabled: true},
		},
	}
}

// Dir returns the folder for settings and saved scans.
func Dir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", errors.New("could not determine the user config directory")
	}
	return filepath.Join(dir, "vanam", "sysvira"), nil
}

func Load(path string) (Settings, error) {
	defaults := Defaults()
	explicit := path != ""
	if !explicit {
		dir, err := Dir()
		if err != nil {
			return defaults, err
		}
		path = filepath.Join(dir, "config.yaml")
	}
	defaults.Path = path
	data, err := os.ReadFile(path)
	if !explicit && errors.Is(err, os.ErrNotExist) {
		return defaults, nil
	}
	if err != nil {
		return defaults, errors.New("could not read the configuration file")
	}
	settings := Defaults()
	settings.Path = path
	if err := yaml.Unmarshal(data, &settings); err != nil {
		return defaults, errors.New("could not parse the configuration file")
	}
	if settings.RefreshInterval <= 0 {
		return defaults, errors.New("refresh_interval must be a positive duration")
	}
	settings.RefreshMillis = settings.RefreshInterval.Milliseconds()
	return settings.Normalize(), nil
}

// Normalize replaces invalid values with safe defaults.
func (s Settings) Normalize() Settings {
	d := Defaults()
	if s.RefreshMillis > 0 {
		s.RefreshInterval = time.Duration(s.RefreshMillis) * time.Millisecond
	}
	s.RefreshInterval = min(max(s.RefreshInterval, 500*time.Millisecond), time.Minute)
	s.RefreshMillis = s.RefreshInterval.Milliseconds()
	pick := func(value *string, fallback string, allowed ...string) {
		if !slices.Contains(allowed, *value) {
			*value = fallback
		}
	}
	pick(&s.Theme, d.Theme, "system", "light", "dark")
	pick(&s.Accent, d.Accent, "teal", "blue", "violet", "amber", "rose")
	pick(&s.Density, d.Density, "comfortable", "compact")
	pick(&s.Units, d.Units, "binary", "decimal")
	cards := make([]string, 0, len(s.Dashboard))
	for _, card := range s.Dashboard {
		if slices.Contains(Cards, card) && !slices.Contains(cards, card) {
			cards = append(cards, card)
		}
	}
	s.Dashboard = cards
	folders := make([]string, 0, len(s.WatchFolders))
	for _, folder := range s.WatchFolders {
		if folder = filepath.Clean(folder); filepath.IsAbs(folder) && !slices.Contains(folders, folder) && len(folders) < 10 {
			folders = append(folders, folder)
		}
	}
	s.WatchFolders = folders
	s.Rules = CheckRules(s.Rules, d.Rules)
	return s
}

// CheckRules returns every rule in defaults, with invalid limits replaced.
func CheckRules(given, defaults map[string]Rule) map[string]Rule {
	rules := make(map[string]Rule, len(defaults))
	for name, fallback := range defaults {
		rule, ok := given[name]
		if !ok {
			rule = fallback
		}
		if fallback.Threshold > 0 && (rule.Threshold < 1 || rule.Threshold > 100) {
			rule.Threshold = fallback.Threshold
		}
		if fallback.Seconds > 0 && (rule.Seconds < 1 || rule.Seconds > 3600) {
			rule.Seconds = fallback.Seconds
		}
		if fallback.Critical > 0 {
			if rule.Critical < 1 || rule.Critical > 100 {
				rule.Critical = fallback.Critical
			}
			// Critical can't come before the warning. A battery counts down.
			if name == "battery" {
				rule.Critical = min(rule.Critical, rule.Threshold)
			} else {
				rule.Critical = max(rule.Critical, rule.Threshold)
			}
		}
		rules[name] = rule
	}
	return rules
}

// Save writes settings atomically so a crash can't leave a partial file.
func Save(s Settings) error {
	if s.Path == "" {
		return errors.New("no configuration path is available")
	}
	data, err := yaml.Marshal(s)
	if err != nil {
		return errors.New("could not encode the settings")
	}
	return WriteFile(s.Path, data)
}

// WriteFile replaces a file atomically, readable by the current user only.
func WriteFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return errors.New("could not create the folder")
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".sysvira-*")
	if err != nil {
		return errors.New("could not write the file")
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temp.Name(), path)
	}
	if err != nil {
		return errors.New("could not write the file")
	}
	return nil
}
