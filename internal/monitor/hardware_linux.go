package monitor

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/run"
)

func readText(path string) string {
	data, _ := os.ReadFile(path)
	return strings.TrimSpace(string(data))
}

func readNumber(path string) (float64, bool) {
	value, err := strconv.ParseFloat(readText(path), 64)
	return value, err == nil
}

func readBattery() Battery {
	battery := Battery{Status: domain.OK()}
	supplies, _ := filepath.Glob("/sys/class/power_supply/*")
	for _, supply := range supplies {
		switch readText(supply + "/type") {
		case "Mains", "USB":
			battery.PluggedIn = battery.PluggedIn || readText(supply+"/online") == "1"
		case "Battery":
			if battery.Present || readText(supply+"/scope") == "Device" {
				continue
			}
			battery.Present = true
			if value, ok := readNumber(supply + "/capacity"); ok {
				battery.Percent = &value
			}
			battery.Charging = readText(supply+"/status") == "Charging"
			energy, okEnergy := readNumber(supply + "/energy_now")
			power, okPower := readNumber(supply + "/power_now")
			if okEnergy && okPower && power > 0 && !battery.Charging {
				battery.Minutes = domain.Ptr(int(energy / power * 60))
			}
		}
	}
	return battery
}

func readFans() []Sensor {
	var fans []Sensor
	paths, _ := filepath.Glob("/sys/class/hwmon/hwmon*/fan*_input")
	for _, path := range paths {
		value, ok := readNumber(path)
		if !ok {
			continue
		}
		name := readText(strings.TrimSuffix(path, "_input") + "_label")
		if name == "" {
			name = readText(filepath.Dir(path)+"/name") + " " + strings.TrimSuffix(filepath.Base(path), "_input")
		}
		fans = append(fans, Sensor{Name: domain.Clean(name), Kind: "fan", Value: value})
	}
	return fans
}

func readGPUs(ctx context.Context) ([]GPU, error) {
	gpus := nvidia(ctx)
	cards, _ := filepath.Glob("/sys/class/drm/card[0-9]*/device")
	for _, card := range cards {
		if strings.Contains(filepath.Base(filepath.Dir(card)), "-") {
			continue
		}
		busy, ok := readNumber(card + "/gpu_busy_percent")
		if !ok {
			continue
		}
		gpu := GPU{Name: "AMD GPU", Percent: &busy}
		used, okUsed := readNumber(card + "/mem_info_vram_used")
		total, okTotal := readNumber(card + "/mem_info_vram_total")
		if okUsed && okTotal {
			gpu.Memory = &domain.Usage{Used: uint64(used), Total: uint64(total)}
		}
		if inputs, _ := filepath.Glob(card + "/hwmon/hwmon*/temp1_input"); len(inputs) > 0 {
			if value, ok := readNumber(inputs[0]); ok {
				gpu.Temperature = domain.Ptr(value / 1000)
			}
		}
		gpus = append(gpus, gpu)
	}
	return gpus, nil
}

func readWiFi() ([]WiFi, error) {
	return parseWireless(readText("/proc/net/wireless")), nil
}

func parseWireless(text string) []WiFi {
	var result []WiFi
	for line := range strings.Lines(text) {
		name, rest, ok := strings.Cut(line, ":")
		fields := strings.Fields(rest)
		if !ok || len(fields) < 3 {
			continue
		}
		quality, err := strconv.ParseFloat(strings.TrimSuffix(fields[1], "."), 64)
		if err != nil {
			continue
		}
		// Drivers report link quality out of 70.
		result = append(result, WiFi{Interface: strings.TrimSpace(name), Signal: int(min(100, quality*100/70))})
	}
	return result
}

// ReadDiskHealth asks smartctl for each disk's own health verdict. It usually
// needs extra rights, which the status explains.
func ReadDiskHealth(ctx context.Context) ([]DiskHealth, domain.Status) {
	disks := []DiskHealth{}
	entries, _ := os.ReadDir("/sys/block")
	readable, missing := false, false
	for _, entry := range entries {
		name := entry.Name()
		if _, err := os.Stat("/sys/block/" + name + "/device"); err != nil {
			continue
		}
		disk := DiskHealth{Name: strings.TrimSpace(name + " " + domain.Clean(readText("/sys/block/"+name+"/device/model"))), Kind: "SSD", Health: "unknown"}
		if readText("/sys/block/"+name+"/queue/rotational") == "1" {
			disk.Kind = "HDD"
		}
		if sectors, ok := readNumber("/sys/block/" + name + "/size"); ok {
			disk.Size = uint64(sectors) * 512
		}
		out, err := run.Output(ctx, 5*time.Second, "smartctl", "--health", "--json", "/dev/"+name)
		missing = missing || errors.Is(err, errors.ErrUnsupported)
		var report struct {
			Status *struct {
				Passed bool `json:"passed"`
			} `json:"smart_status"`
		}
		if json.Unmarshal(out, &report) == nil && report.Status != nil {
			readable = true
			disk.Health = "failing"
			if report.Status.Passed {
				disk.Health = "healthy"
			}
		}
		disks = append(disks, disk)
	}
	switch {
	case readable:
		return disks, domain.OK()
	case missing:
		return disks, domain.Status{State: domain.Unsupported, Detail: "Install smartmontools to read disk health."}
	case len(disks) == 0:
		return disks, domain.Status{State: domain.Unsupported, Detail: "No physical disks were found."}
	}
	return disks, domain.Status{State: domain.Permission, Detail: "Disk health needs administrator access on this system."}
}
