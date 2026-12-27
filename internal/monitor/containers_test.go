//go:build linux

package monitor

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/vanam-san/sysvira/internal/domain"
)

func TestContainerReader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	var round atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("GET /containers/json", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `[{"Id":"a1","Names":["/web"],"Image":"nginx","State":"running","Status":"Up 2 hours (unhealthy)"},{"Id":"b2","Names":["/old"],"Image":"x","State":"exited"}]`)
	})
	mux.HandleFunc("GET /containers/a1/stats", func(w http.ResponseWriter, _ *http.Request) {
		n := round.Add(1)
		fmt.Fprintf(w, `{"cpu_stats":{"cpu_usage":{"total_usage":%d},"system_cpu_usage":%d},"memory_stats":{"usage":1000,"stats":{"inactive_file":300}},"networks":{"eth0":{"rx_bytes":%d,"tx_bytes":0}},"blkio_stats":{"io_service_bytes_recursive":null}}`, n*25, n*100, n*5000)
	})
	server := &http.Server{Handler: mux}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()
	r := ContainerReader{sockets: []string{path}}
	first, status := r.Read(context.Background())
	if status.State != domain.Available || len(first) != 2 || first[0].CPU != nil || *first[0].Memory != 700 || first[0].Health != "unhealthy" || first[1].Memory != nil {
		t.Fatalf("unexpected first reading: %+v, %+v", first, status)
	}
	second, _ := r.Read(context.Background())
	if second[0].CPU == nil || *second[0].CPU != 25 || second[0].Network == nil || *second[0].Network <= 0 || second[0].Disk != nil {
		t.Fatalf("unexpected rates: %+v", second[0])
	}
}

func TestToolNumbers(t *testing.T) {
	if got := toolSize("24.5MiB / 31GiB"); got == nil || *got != 24.5*(1<<20) {
		t.Fatalf("size = %v", got)
	}
	if got := toolSize("--"); got != nil {
		t.Fatalf("size = %v, want none", *got)
	}
	if got := toolPercent("--"); got != nil {
		t.Fatalf("percent = %v, want none", *got)
	}
}
