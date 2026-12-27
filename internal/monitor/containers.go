package monitor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vanam-san/sysvira/internal/domain"
)

// ContainerUse is one container with numbers that can be drawn. CPU is a share
// of the whole computer, and rates are bytes a second.
type ContainerUse struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Image   string   `json:"image"`
	State   string   `json:"state"`
	Health  string   `json:"health"` // healthy, unhealthy, starting or empty
	CPU     *float64 `json:"cpu"`
	Memory  *float64 `json:"memory"`
	Network *float64 `json:"network"`
	Disk    *float64 `json:"disk"`
}

const maxContainers = 200

// ContainerReader reads containers over the local Docker or Podman socket. It
// keeps the previous counters to work out rates. It isn't safe for concurrent
// use.
type ContainerReader struct {
	client *http.Client
	before map[string]containerCount
	// sockets can be replaced in tests.
	sockets []string
}

type containerCount struct {
	at                        time.Time
	cpu, system               uint64
	in, out, read, write      uint64
	hasSystem, hasNet, hasBlk bool
}

func (r *ContainerReader) connect() bool {
	if r.client != nil {
		return true
	}
	paths := r.sockets
	if paths == nil {
		paths = containerSockets
	}
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		r.client = &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 4, IdleConnTimeout: time.Minute, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "unix", path)
		}}}
		return true
	}
	return false
}

func (r *ContainerReader) get(ctx context.Context, path string, into any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://containers"+path, nil)
	if err != nil {
		return err
	}
	response, err := r.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New("the container service answered " + strconv.Itoa(response.StatusCode))
	}
	return json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(into)
}

// Read lists containers. Without a socket it falls back to the command line
// tools, which give no exact network or disk counters.
func (r *ContainerReader) Read(ctx context.Context) ([]ContainerUse, domain.Status) {
	if !r.connect() {
		return containersFromTool(ctx)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var list []struct {
		ID, Image, State, Status string
		Names                    []string
	}
	if err := r.get(ctx, "/containers/json?all=1", &list); err != nil {
		r.client = nil
		return []ContainerUse{}, domain.StatusOf(err, "containers")
	}
	list = list[:min(len(list), maxContainers)]
	result, counts := make([]ContainerUse, len(list)), make([]*containerCount, len(list))
	var group sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i, item := range list {
		name := item.ID
		if len(item.Names) > 0 {
			name = strings.TrimPrefix(item.Names[0], "/")
		}
		result[i] = ContainerUse{ID: domain.Clean(item.ID), Name: domain.Clean(name), Image: domain.Clean(item.Image), State: domain.Clean(item.State)}
		for _, health := range []string{"unhealthy", "healthy", "starting"} {
			if strings.Contains(item.Status, "("+health) || strings.Contains(item.Status, "health: "+health) {
				result[i].Health = health
				break
			}
		}
		if item.State != "running" {
			continue
		}
		group.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			counts[i] = r.count(ctx, item.ID, &result[i])
		})
	}
	group.Wait()
	next := map[string]containerCount{}
	for i, count := range counts {
		if count == nil {
			continue
		}
		next[result[i].ID] = *count
		if before, ok := r.before[result[i].ID]; ok {
			containerRate(before, *count, &result[i])
		}
	}
	r.before = next
	return result, domain.OK()
}

func (r *ContainerReader) count(ctx context.Context, id string, into *ContainerUse) *containerCount {
	var stats struct {
		CPU struct {
			Usage struct {
				Total uint64 `json:"total_usage"`
			} `json:"cpu_usage"`
			System uint64 `json:"system_cpu_usage"`
		} `json:"cpu_stats"`
		Memory struct {
			Usage uint64            `json:"usage"`
			Stats map[string]uint64 `json:"stats"`
		} `json:"memory_stats"`
		Networks map[string]struct {
			In  uint64 `json:"rx_bytes"`
			Out uint64 `json:"tx_bytes"`
		} `json:"networks"`
		Blocks struct {
			Bytes []struct {
				Op    string `json:"op"`
				Value uint64 `json:"value"`
			} `json:"io_service_bytes_recursive"`
		} `json:"blkio_stats"`
	}
	if err := r.get(ctx, "/containers/"+url.PathEscape(id)+"/stats?stream=false&one-shot=true", &stats); err != nil {
		return nil
	}
	if used := stats.Memory.Usage; used > 0 {
		// Cache that the kernel can drop isn't memory the app needs.
		if cache := stats.Memory.Stats["inactive_file"]; cache < used {
			used -= cache
		}
		into.Memory = domain.Ptr(float64(used))
	}
	count := &containerCount{at: time.Now(), cpu: stats.CPU.Usage.Total, system: stats.CPU.System, hasSystem: stats.CPU.System > 0, hasNet: stats.Networks != nil, hasBlk: stats.Blocks.Bytes != nil}
	for _, network := range stats.Networks {
		count.in += network.In
		count.out += network.Out
	}
	for _, block := range stats.Blocks.Bytes {
		switch strings.ToLower(block.Op) {
		case "read":
			count.read += block.Value
		case "write":
			count.write += block.Value
		}
	}
	return count
}

func containerRate(before, now containerCount, into *ContainerUse) {
	elapsed := now.at.Sub(before.at).Seconds()
	if elapsed <= 0 {
		return
	}
	if now.hasSystem && now.cpu >= before.cpu && now.system > before.system {
		into.CPU = domain.Ptr(min(100, 100*float64(now.cpu-before.cpu)/float64(now.system-before.system)))
	}
	if a, b := before.in+before.out, now.in+now.out; now.hasNet && b >= a {
		into.Network = domain.Ptr(float64(b-a) / elapsed)
	}
	if a, b := before.read+before.write, now.read+now.write; now.hasBlk && b >= a {
		into.Disk = domain.Ptr(float64(b-a) / elapsed)
	}
}

func containersFromTool(ctx context.Context) ([]ContainerUse, domain.Status) {
	list, status := ReadContainers(ctx)
	result := make([]ContainerUse, 0, len(list))
	for _, item := range list {
		result = append(result, ContainerUse{ID: item.ID, Name: item.Name, Image: item.Image, State: item.State, CPU: toolPercent(item.CPU), Memory: toolSize(item.Memory)})
	}
	if status.State == domain.Available && len(list) > 0 {
		status = domain.Status{State: domain.Partial, Detail: "This system gives no exact network and disk use for containers."}
	}
	return result, status
}

// toolPercent reads "12.3%", which counts one core as 100%.
func toolPercent(text string) *float64 {
	value, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(text), "%"), 64)
	if err != nil {
		return nil
	}
	return domain.Ptr(value / float64(runtime.NumCPU()))
}

// toolSize reads the first part of "24.5MiB / 31GiB".
func toolSize(text string) *float64 {
	text, _, _ = strings.Cut(text, "/")
	text = strings.TrimSpace(text)
	units := []struct {
		name string
		size float64
	}{{"KiB", 1 << 10}, {"MiB", 1 << 20}, {"GiB", 1 << 30}, {"TiB", 1 << 40}, {"kB", 1e3}, {"MB", 1e6}, {"GB", 1e9}, {"TB", 1e12}, {"B", 1}}
	for _, unit := range units {
		if number, ok := strings.CutSuffix(text, unit.name); ok {
			if value, err := strconv.ParseFloat(strings.TrimSpace(number), 64); err == nil {
				return domain.Ptr(value * unit.size)
			}
			return nil
		}
	}
	return nil
}
