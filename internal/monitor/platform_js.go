package monitor

import (
	"context"
	"errors"

	"github.com/vanam-san/sysvira/internal/domain"
)

// A web page can't read the computer. The web demo always uses sample data, so
// these only let the package compile and report that nothing is available.

const hasLoad = false

func listProcesses(context.Context) ([]Process, error)     { return nil, errors.ErrUnsupported }
func readThreads(context.Context, int32) ([]Thread, error) { return nil, errors.ErrUnsupported }
func openFiles(int32) ([]string, error)                    { return nil, errors.ErrUnsupported }
func readLimits(int32) []Limit                             { return []Limit{} }
func skipVolume(_, _, _ string) bool                       { return true }
func wholeDisk(string) bool                                { return false }
func readBattery() Battery {
	return Battery{Status: domain.StatusOf(errors.ErrUnsupported, "battery")}
}
func readFans() []Sensor                      { return nil }
func readGPUs(context.Context) ([]GPU, error) { return nil, errors.ErrUnsupported }
func readWiFi() ([]WiFi, error)               { return nil, errors.ErrUnsupported }

func WhoUses(context.Context, string) ([]FileUser, domain.Status) {
	return []FileUser{}, domain.StatusOf(errors.ErrUnsupported, "open files")
}

func ReadDiskHealth(context.Context) ([]DiskHealth, domain.Status) {
	return []DiskHealth{}, domain.StatusOf(errors.ErrUnsupported, "disk health")
}
