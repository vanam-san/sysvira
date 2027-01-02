package engine

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"runtime"
	"time"

	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/monitor"
)

// Report is a system summary that is safe to share. It leaves out the computer
// name, user names, IP addresses, Wi-Fi names, file paths and command lines.
type Report struct {
	Generated time.Time                `json:"generated"`
	App       string                   `json:"app"`
	System    string                   `json:"system"`
	Kernel    string                   `json:"kernel"`
	Arch      string                   `json:"arch"`
	Cores     int                      `json:"logicalCores"`
	Uptime    string                   `json:"uptime"`
	CPU       *float64                 `json:"cpuPercent"`
	Memory    *domain.Usage            `json:"memory"`
	Swap      *domain.Usage            `json:"swap"`
	Volumes   []ReportVolume           `json:"volumes"`
	GPUs      []monitor.GPU            `json:"gpus"`
	Disks     []monitor.DiskHealth     `json:"disks"`
	Sensors   []monitor.Sensor         `json:"sensors"`
	Processes int                      `json:"processes"`
	Services  map[string]int           `json:"services"`
	Startup   int                      `json:"startupApps"`
	Listening int                      `json:"listeningPorts"`
	Statuses  map[string]domain.Status `json:"capabilities"`
}

type ReportVolume struct {
	Label string       `json:"label"`
	Type  string       `json:"type"`
	Usage domain.Usage `json:"usage"`
}

func (e *Engine) Report(ctx context.Context, version string) Report {
	view, health, items := e.Overview(5), e.Health(ctx), e.Inventory(ctx)
	report := Report{
		Generated: time.Now().UTC().Truncate(time.Second), App: "Sysvira " + version, System: view.Host.OS, Kernel: view.Host.Version, Arch: runtime.GOARCH,
		Cores: len(view.Cores), CPU: view.CPU, Memory: view.Memory, Swap: view.Swap, Volumes: []ReportVolume{}, GPUs: view.Hardware.GPUs, Disks: health.Disks,
		Sensors: view.Hardware.Sensors, Services: map[string]int{}, Startup: len(items.Startup.Items), Statuses: view.Statuses,
	}
	if view.Host.Uptime != nil {
		report.Uptime = domain.Span(time.Duration(*view.Host.Uptime) * time.Second)
	}
	if view.Processes != nil {
		report.Processes = *view.Processes
	}
	for i, volume := range view.Volumes {
		report.Volumes = append(report.Volumes, ReportVolume{fmt.Sprintf("Volume %d", i+1), volume.Type, volume.Usage})
	}
	for _, item := range items.Services.Items {
		report.Services[item.State]++
	}
	for _, row := range e.Sockets().Rows {
		if row.Listening() {
			report.Listening++
		}
	}
	report.Statuses["disk health"] = health.DiskStatus
	report.Statuses["services"] = items.Services.Status
	if status := report.Statuses["disk"]; status.State == domain.Partial {
		// The full text names drives, which the report calls "Volume 1" and so on.
		status.Detail = "This account isn't allowed to read disk activity for some drives."
		report.Statuses["disk"] = status
	}
	return report
}

func (r Report) JSON() ([]byte, error) { return json.MarshalIndent(r, "", "  ") }

//go:embed report.html
var reportHTML string

var reportTemplate = template.Must(template.New("report").Funcs(template.FuncMap{
	"bytes": FormatBytes,
	"percent": func(value *float64) string {
		if value == nil {
			return "Unavailable"
		}
		return fmt.Sprintf("%.0f%%", *value)
	},
	"used": func(u *domain.Usage) string {
		if u == nil {
			return "Unavailable"
		}
		if u.Total == 0 {
			return "None"
		}
		return fmt.Sprintf("%s of %s (%.0f%%)", FormatBytes(u.Used), FormatBytes(u.Total), u.Percent())
	},
	"ptr": func(u domain.Usage) *domain.Usage { return &u },
}).Parse(reportHTML))

func (r Report) HTML() ([]byte, error) {
	var out bytes.Buffer
	err := reportTemplate.Execute(&out, r)
	return out.Bytes(), err
}

// FormatBytes writes a size with binary units.
func FormatBytes(value uint64) string { return domain.Bytes(value) }
