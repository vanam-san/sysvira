package inventory

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/run"
)

// startup reads desktop autostart entries. A user entry replaces a system entry
// with the same file name, as desktops do.
func startup(context.Context) ([]Item, domain.Status) {
	config, _ := os.UserConfigDir()
	byName := map[string]Item{}
	for _, source := range []struct{ dir, scope string }{{"/etc/xdg/autostart", "All users"}, {filepath.Join(config, "autostart"), "Current user"}} {
		files, _ := filepath.Glob(filepath.Join(source.dir, "*.desktop"))
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			id := filepath.Base(file)
			byName[id] = parseDesktop(id, source.scope, string(data))
		}
	}
	items := make([]Item, 0, len(byName))
	for _, item := range byName {
		items = append(items, item)
	}
	return items, domain.OK()
}

func parseDesktop(id, scope, text string) Item {
	item := Item{ID: id, Name: strings.TrimSuffix(id, ".desktop"), State: "enabled", Start: "At sign-in", Detail: scope}
	section := ""
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			section = line
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || section != "[Desktop Entry]" {
			continue
		}
		switch strings.TrimSpace(key) {
		case "Name":
			item.Name = domain.Clean(value)
		case "Hidden":
			if strings.TrimSpace(value) == "true" {
				item.State = "disabled"
			}
		case "X-GNOME-Autostart-enabled":
			if strings.TrimSpace(value) == "false" {
				item.State = "disabled"
			}
		}
	}
	return item
}

func services(ctx context.Context) ([]Item, domain.Status) {
	out, err := run.Output(ctx, 5*time.Second, "systemctl", "list-units", "--type=service", "--all", "--output=json", "--no-pager")
	if err != nil {
		return nil, domain.StatusOf(err, "services")
	}
	files, _ := run.Output(ctx, 5*time.Second, "systemctl", "list-unit-files", "--type=service", "--output=json", "--no-pager")
	return parseServices(out, files)
}

func parseServices(units, files []byte) ([]Item, domain.Status) {
	var rows []struct{ Unit, Load, Active, Sub, Description string }
	if json.Unmarshal(units, &rows) != nil {
		return nil, domain.Status{State: domain.Unavailable, Detail: "systemd returned an unexpected answer."}
	}
	var startups []struct {
		File  string `json:"unit_file"`
		State string `json:"state"`
	}
	_ = json.Unmarshal(files, &startups)
	start := make(map[string]string, len(startups))
	for _, row := range startups {
		start[row.File] = row.State
	}
	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		if row.Load == "not-found" {
			continue
		}
		state := row.Sub
		switch {
		case row.Active == "failed":
			state = "failed"
		case row.Active == "inactive":
			state = "stopped"
		}
		items = append(items, Item{ID: row.Unit, Name: strings.TrimSuffix(row.Unit, ".service"), State: state, Start: start[row.Unit], Detail: domain.Clean(row.Description)})
	}
	return items, domain.OK()
}

func tasks(ctx context.Context) ([]Item, domain.Status) {
	out, err := run.Output(ctx, 5*time.Second, "systemctl", "list-timers", "--all", "--output=json", "--no-pager")
	if err != nil {
		return nil, domain.StatusOf(err, "timers")
	}
	return parseTimers(out)
}

func parseTimers(out []byte) ([]Item, domain.Status) {
	var rows []struct {
		Next      *int64
		Unit      string
		Activates string
	}
	if json.Unmarshal(out, &rows) != nil {
		return nil, domain.Status{State: domain.Unavailable, Detail: "systemd returned an unexpected answer."}
	}
	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		item := Item{ID: row.Unit, Name: strings.TrimSuffix(row.Unit, ".timer"), State: "inactive", Start: "Timer", Detail: "Runs " + row.Activates}
		if row.Next != nil && *row.Next > 0 {
			item.State, item.Next = "scheduled", *row.Next/1000
		}
		items = append(items, item)
	}
	return items, domain.OK()
}
