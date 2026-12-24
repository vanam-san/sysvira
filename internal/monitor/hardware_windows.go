package monitor

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/yusufpapurcu/wmi"
	"golang.org/x/sys/windows"

	"github.com/vanam-san/sysvira/internal/domain"
)

var (
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	getSystemPowerStatus = kernel32.NewProc("GetSystemPowerStatus")

	pdh                  = windows.NewLazySystemDLL("pdh.dll")
	pdhOpenQuery         = pdh.NewProc("PdhOpenQueryW")
	pdhAddEnglishCounter = pdh.NewProc("PdhAddEnglishCounterW")
	pdhCollectQueryData  = pdh.NewProc("PdhCollectQueryData")
	pdhGetFormattedArray = pdh.NewProc("PdhGetFormattedCounterArrayW")
	createDXGIFactory1   = windows.NewLazySystemDLL("dxgi.dll").NewProc("CreateDXGIFactory1")
	wlanapi              = windows.NewLazySystemDLL("wlanapi.dll")
	wlanOpenHandle       = wlanapi.NewProc("WlanOpenHandle")
	wlanCloseHandle      = wlanapi.NewProc("WlanCloseHandle")
	wlanEnumInterfaces   = wlanapi.NewProc("WlanEnumInterfaces")
	wlanQueryInterface   = wlanapi.NewProc("WlanQueryInterface")
	wlanFreeMemory       = wlanapi.NewProc("WlanFreeMemory")
)

func readBattery() Battery {
	var status struct {
		ACLine, Flag, Percent, System byte
		Seconds, FullSeconds          uint32
	}
	if ok, _, err := getSystemPowerStatus.Call(uintptr(unsafe.Pointer(&status))); ok == 0 {
		return Battery{Status: domain.StatusOf(err, "battery")}
	}
	battery := Battery{Status: domain.OK(), PluggedIn: status.ACLine == 1, Present: status.Flag != 255 && status.Flag&128 == 0}
	if !battery.Present {
		return battery
	}
	battery.Charging = status.Flag&8 != 0
	if status.Percent <= 100 {
		battery.Percent = domain.Ptr(float64(status.Percent))
	}
	if status.Seconds != 0xFFFFFFFF {
		battery.Minutes = domain.Ptr(int(status.Seconds / 60))
	}
	return battery
}

func readFans() []Sensor { return nil }

type adapter struct {
	name     string
	luid     string
	total    uint64
	software bool
}

// adapters lists display adapters through DXGI, which links names to the LUIDs
// used by the performance counters.
func adapters() []adapter {
	factoryID := windows.GUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba, Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	var factory unsafe.Pointer
	if createDXGIFactory1.Find() != nil {
		return nil
	}
	if code, _, _ := createDXGIFactory1.Call(uintptr(unsafe.Pointer(&factoryID)), uintptr(unsafe.Pointer(&factory))); code != 0 {
		return nil
	}
	defer comCall(factory, 2)
	var result []adapter
	for index := uintptr(0); index < 16; index++ {
		var item unsafe.Pointer
		if comCall(factory, 12, index, uintptr(unsafe.Pointer(&item))) != 0 {
			break
		}
		var desc struct {
			Description                             [128]uint16
			Vendor, Device, SubSystem, Revision     uint32
			DedicatedVideo, DedicatedSystem, Shared uintptr
			LUIDLow                                 uint32
			LUIDHigh                                int32
			Flags                                   uint32
		}
		if comCall(item, 10, uintptr(unsafe.Pointer(&desc))) == 0 {
			result = append(result, adapter{
				name: domain.Clean(windows.UTF16ToString(desc.Description[:])), total: uint64(desc.DedicatedVideo), software: desc.Flags&2 != 0,
				luid: hex8(uint32(desc.LUIDHigh)) + "_" + hex8(desc.LUIDLow),
			})
		}
		comCall(item, 2)
	}
	return result
}

func hex8(value uint32) string {
	text := strconv.FormatUint(uint64(value), 16)
	return "0x" + "00000000"[len(text):] + text
}

func comCall(object unsafe.Pointer, method int, args ...uintptr) uintptr {
	table := *(*unsafe.Pointer)(object)
	function := *(*uintptr)(unsafe.Add(table, uintptr(method)*unsafe.Sizeof(uintptr(0))))
	code, _, _ := syscall.SyscallN(function, append([]uintptr{uintptr(object)}, args...)...)
	return code
}

var (
	gpuMu       sync.Mutex
	gpuQuery    windows.Handle
	gpuEngine   windows.Handle
	gpuMemory   windows.Handle
	gpuFailed   bool
	gpuInstance = regexp.MustCompile(`luid_(0x[0-9A-Fa-f]{8}_0x[0-9A-Fa-f]{8})_phys_\d+(?:_eng_\d+_engtype_(.*))?`)
)

type counterItem struct {
	Name   *uint16
	Status uint32
	_      uint32
	Value  float64
}

func counterValues(counter windows.Handle) map[string]float64 {
	const asDouble, moreData = 0x200, 0x800007D2
	var size, count uint32
	code, _, _ := pdhGetFormattedArray.Call(uintptr(counter), asDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if uint32(code) != moreData || size == 0 {
		return nil
	}
	buffer := make([]uint64, size/8+1)
	code, _, _ = pdhGetFormattedArray.Call(uintptr(counter), asDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buffer[0])))
	if code != 0 {
		return nil
	}
	values := make(map[string]float64, count)
	for _, item := range unsafe.Slice((*counterItem)(unsafe.Pointer(&buffer[0])), count) {
		if item.Status <= 1 {
			values[windows.UTF16PtrToString(item.Name)] += item.Value
		}
	}
	return values
}

func readGPUs(ctx context.Context) ([]GPU, error) {
	gpuMu.Lock()
	defer gpuMu.Unlock()
	if gpuFailed {
		return nil, errors.ErrUnsupported
	}
	if gpuQuery == 0 {
		if code, _, _ := pdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&gpuQuery))); code != 0 {
			gpuFailed = true
			return nil, errors.ErrUnsupported
		}
		add := func(path string, counter *windows.Handle) uintptr {
			name, _ := windows.UTF16PtrFromString(path)
			code, _, _ := pdhAddEnglishCounter.Call(uintptr(gpuQuery), uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(counter)))
			return code
		}
		if add(`\GPU Engine(*)\Utilization Percentage`, &gpuEngine) != 0 {
			gpuFailed = true
			return nil, errors.ErrUnsupported
		}
		add(`\GPU Adapter Memory(*)\Dedicated Usage`, &gpuMemory)
	}
	pdhCollectQueryData.Call(uintptr(gpuQuery))

	// Each engine type is summed over processes. The busiest type is the
	// adapter's load, which is how Task Manager reports it.
	load := map[string]map[string]float64{}
	for name, value := range counterValues(gpuEngine) {
		if match := gpuInstance.FindStringSubmatch(name); match != nil {
			if load[match[1]] == nil {
				load[match[1]] = map[string]float64{}
			}
			load[match[1]][match[2]] += value
		}
	}
	memory := map[string]float64{}
	if gpuMemory != 0 {
		for name, value := range counterValues(gpuMemory) {
			if match := gpuInstance.FindStringSubmatch(name); match != nil {
				memory[match[1]] += value
			}
		}
	}
	extra := nvidia(ctx)
	gpus := []GPU{}
	for _, item := range adapters() {
		if item.software {
			continue
		}
		gpu := GPU{Name: item.name}
		for luid, engines := range load {
			if !strings.EqualFold(luid, item.luid) {
				continue
			}
			busiest := 0.0
			for _, value := range engines {
				busiest = max(busiest, value)
			}
			gpu.Percent = domain.Ptr(min(100, busiest))
		}
		for luid, used := range memory {
			if strings.EqualFold(luid, item.luid) && item.total > 0 {
				gpu.Memory = &domain.Usage{Used: uint64(used), Total: item.total}
			}
		}
		for _, n := range extra {
			if n.Name == item.name {
				gpu.Temperature, gpu.Watts = n.Temperature, n.Watts
			}
		}
		gpus = append(gpus, gpu)
	}
	return gpus, nil
}

func readWiFi() ([]WiFi, error) {
	if wlanOpenHandle.Find() != nil {
		return nil, errors.ErrUnsupported
	}
	var version uint32
	var handle windows.Handle
	if code, _, _ := wlanOpenHandle.Call(2, 0, uintptr(unsafe.Pointer(&version)), uintptr(unsafe.Pointer(&handle))); code != 0 {
		return nil, errors.ErrUnsupported
	}
	defer wlanCloseHandle.Call(uintptr(handle), 0)
	type info struct {
		GUID        windows.GUID
		Description [256]uint16
		State       uint32
	}
	var list *struct {
		Count, Index uint32
		First        info
	}
	if code, _, _ := wlanEnumInterfaces.Call(uintptr(handle), 0, uintptr(unsafe.Pointer(&list))); code != 0 {
		return nil, windows.Errno(code)
	}
	defer wlanFreeMemory.Call(uintptr(unsafe.Pointer(list)))
	var result []WiFi
	for _, item := range unsafe.Slice(&list.First, list.Count) {
		const connected, currentConnection = 1, 7
		if item.State != connected {
			continue
		}
		var size uint32
		var data *struct {
			State, Mode uint32
			Profile     [256]uint16
			SSIDLength  uint32
			SSID        [32]byte
			BSSType     uint32
			BSSID       [6]byte
			_           [2]byte
			PHY, Index  uint32
			Signal      uint32
			Rx, Tx      uint32
		}
		code, _, _ := wlanQueryInterface.Call(uintptr(handle), uintptr(unsafe.Pointer(&item.GUID)), currentConnection, 0, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&data)), 0)
		if code != 0 {
			return result, windows.Errno(code)
		}
		result = append(result, WiFi{
			Interface: domain.Clean(windows.UTF16ToString(item.Description[:])), SSID: domain.Clean(string(data.SSID[:min(data.SSIDLength, 32)])),
			Signal: int(data.Signal), RxMbps: int(data.Rx / 1000), TxMbps: int(data.Tx / 1000),
		})
		wlanFreeMemory.Call(uintptr(unsafe.Pointer(data)))
	}
	return result, nil
}

// ReadDiskHealth reads the health verdict Windows keeps for each physical disk.
func ReadDiskHealth(context.Context) ([]DiskHealth, domain.Status) {
	var rows []struct {
		FriendlyName string
		HealthStatus uint16
		MediaType    uint16
		Size         uint64
	}
	disks := []DiskHealth{}
	err := wmi.QueryNamespace("SELECT FriendlyName, HealthStatus, MediaType, Size FROM MSFT_PhysicalDisk", &rows, `root\Microsoft\Windows\Storage`)
	for _, row := range rows {
		disk := DiskHealth{Name: domain.Clean(row.FriendlyName), Size: row.Size, Kind: map[uint16]string{3: "HDD", 4: "SSD"}[row.MediaType], Health: "unknown"}
		if health, ok := map[uint16]string{0: "healthy", 1: "warning", 2: "failing"}[row.HealthStatus]; ok {
			disk.Health = health
		}
		disks = append(disks, disk)
	}
	return disks, domain.StatusOf(err, "disk health")
}
