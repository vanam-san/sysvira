package monitor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/sensors"

	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/run"
)

type Battery struct {
	Present   bool          `json:"present"`
	Percent   *float64      `json:"percent"`
	Charging  bool          `json:"charging"`
	PluggedIn bool          `json:"pluggedIn"`
	Minutes   *int          `json:"minutes"`
	Status    domain.Status `json:"status"`
}

type Sensor struct {
	Name  string  `json:"name"`
	Kind  string  `json:"kind"` // temperature or fan
	Value float64 `json:"value"`
	High  float64 `json:"high"`
}

type GPU struct {
	Name        string        `json:"name"`
	Percent     *float64      `json:"percent"`
	Memory      *domain.Usage `json:"memory"`
	Temperature *float64      `json:"temperature"`
	Watts       *float64      `json:"watts"`
}

type DiskHealth struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Size   uint64 `json:"size"`
	Health string `json:"health"` // healthy, warning, failing or unknown
}

type Container struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Image  string `json:"image"`
	State  string `json:"state"`
	CPU    string `json:"cpu"`
	Memory string `json:"memory"`
}

type WiFi struct {
	Interface string `json:"interface"`
	SSID      string `json:"ssid"`
	Signal    int    `json:"signal"`
	RxMbps    int    `json:"rxMbps"`
	TxMbps    int    `json:"txMbps"`
}

// Hardware holds readings that change slowly or cost more to collect.
type Hardware struct {
	Battery  Battery                  `json:"battery"`
	Sensors  []Sensor                 `json:"sensors"`
	GPUs     []GPU                    `json:"gpus"`
	WiFi     []WiFi                   `json:"wifi"`
	Statuses map[string]domain.Status `json:"statuses"`
}

func ReadHardware(ctx context.Context) Hardware {
	result := Hardware{Sensors: []Sensor{}, GPUs: []GPU{}, WiFi: []WiFi{}, Statuses: map[string]domain.Status{}}
	result.Battery = readBattery()

	temperatures, err := sensors.TemperaturesWithContext(ctx)
	for _, t := range temperatures {
		if t.Temperature > 0 && t.Temperature < 150 {
			result.Sensors = append(result.Sensors, Sensor{Name: domain.Clean(t.SensorKey), Kind: "temperature", Value: t.Temperature, High: t.High})
		}
	}
	result.Sensors = append(result.Sensors, readFans()...)
	sort.Slice(result.Sensors, func(i, j int) bool { return result.Sensors[i].Name < result.Sensors[j].Name })
	if len(result.Sensors) > 0 {
		err = nil
	} else if err == nil {
		err = errors.ErrUnsupported
	}
	result.Statuses["sensors"] = domain.StatusOf(err, "temperature sensors")

	gpus, err := readGPUs(ctx)
	result.GPUs = append(result.GPUs, gpus...)
	if err == nil && len(gpus) == 0 {
		err = errors.ErrUnsupported
	}
	result.Statuses["gpu"] = domain.StatusOf(err, "GPU activity")

	wifi, err := readWiFi()
	result.WiFi = append(result.WiFi, wifi...)
	result.Statuses["wifi"] = domain.StatusOf(err, "Wi-Fi details")
	return result
}

// nvidia reads GPU details from the driver's own query tool when installed.
func nvidia(ctx context.Context) []GPU {
	out, err := run.Output(ctx, 3*time.Second, "nvidia-smi", "--query-gpu=name,utilization.gpu,memory.used,memory.total,temperature.gpu,power.draw", "--format=csv,noheader,nounits")
	if err != nil {
		return nil
	}
	return parseNvidia(string(out))
}

func parseNvidia(out string) []GPU {
	var gpus []GPU
	for line := range strings.Lines(out) {
		fields := strings.Split(strings.TrimSpace(line), ", ")
		if len(fields) != 6 {
			continue
		}
		number := func(i int) *float64 {
			value, err := strconv.ParseFloat(fields[i], 64)
			if err != nil {
				return nil
			}
			return &value
		}
		gpu := GPU{Name: domain.Clean(fields[0]), Percent: number(1), Temperature: number(4), Watts: number(5)}
		if used, total := number(2), number(3); used != nil && total != nil {
			gpu.Memory = &domain.Usage{Used: uint64(*used) << 20, Total: uint64(*total) << 20}
		}
		gpus = append(gpus, gpu)
	}
	return gpus
}

// ReadContainers lists local containers with Docker or Podman.
func ReadContainers(ctx context.Context) ([]Container, domain.Status) {
	for _, tool := range []string{"docker", "podman"} {
		out, err := run.Output(ctx, 5*time.Second, tool, "ps", "--all", "--format", "{{json .}}")
		if errors.Is(err, errors.ErrUnsupported) {
			continue
		}
		if err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				return []Container{}, domain.Status{State: domain.Unavailable, Detail: "Couldn't reach " + tool + ". It may be stopped, or your account may not have access."}
			}
			return []Container{}, domain.StatusOf(err, "containers")
		}
		containers := parseContainers(out)
		stats, err := run.Output(ctx, 8*time.Second, tool, "stats", "--no-stream", "--format", "{{json .}}")
		if err == nil {
			addStats(containers, stats)
		}
		return containers, domain.OK()
	}
	return []Container{}, domain.Status{State: domain.Unsupported, Detail: "Docker and Podman aren't installed."}
}

func parseContainers(out []byte) []Container {
	containers := []Container{}
	scanner := bufio.NewScanner(bytes.NewReader(out))
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() && len(containers) < 200 {
		var row struct{ ID, Names, Image, State string }
		if json.Unmarshal(scanner.Bytes(), &row) == nil && row.ID != "" {
			containers = append(containers, Container{ID: row.ID, Name: domain.Clean(row.Names), Image: domain.Clean(row.Image), State: domain.Clean(row.State)})
		}
	}
	return containers
}

func addStats(containers []Container, out []byte) {
	scanner := bufio.NewScanner(bytes.NewReader(out))
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var row struct{ ID, CPUPerc, MemUsage string }
		if json.Unmarshal(scanner.Bytes(), &row) != nil || row.ID == "" {
			continue
		}
		for i := range containers {
			if strings.HasPrefix(containers[i].ID, row.ID) || strings.HasPrefix(row.ID, containers[i].ID) {
				containers[i].CPU, containers[i].Memory = row.CPUPerc, row.MemUsage
			}
		}
	}
}
