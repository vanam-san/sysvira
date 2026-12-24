package inventory

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/yusufpapurcu/wmi"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/vanam-san/sysvira/internal/domain"
)

const explorer = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\`

func startup(context.Context) ([]Item, domain.Status) {
	var items []Item
	for _, source := range []struct {
		root           registry.Key
		path, approved string
		scope          string
	}{
		{registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, "Run", "Current user"},
		{registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Run`, "Run", "All users"},
		{registry.LOCAL_MACHINE, `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`, "Run32", "All users"},
	} {
		key, err := registry.OpenKey(source.root, source.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		names, _ := key.ReadValueNames(-1)
		key.Close()
		for _, name := range names {
			if name != "" {
				items = append(items, Item{ID: source.scope + source.approved + name, Name: domain.Clean(name), State: approved(source.root, source.approved, name), Start: "At sign-in", Detail: source.scope})
			}
		}
	}
	for _, source := range []struct {
		root  registry.Key
		dir   string
		scope string
	}{
		{registry.CURRENT_USER, os.Getenv("APPDATA"), "Current user"},
		{registry.LOCAL_MACHINE, os.Getenv("ProgramData"), "All users"},
	} {
		entries, _ := os.ReadDir(filepath.Join(source.dir, `Microsoft\Windows\Start Menu\Programs\Startup`))
		for _, entry := range entries {
			if name := entry.Name(); !strings.EqualFold(name, "desktop.ini") {
				items = append(items, Item{ID: source.scope + name, Name: domain.Clean(strings.TrimSuffix(name, filepath.Ext(name))), State: approved(source.root, "StartupFolder", name), Start: "At sign-in", Detail: source.scope})
			}
		}
	}
	return items, domain.OK()
}

// approved reads the on/off switch that Task Manager stores. An odd first byte
// means the user turned the entry off.
func approved(root registry.Key, group, name string) string {
	key, err := registry.OpenKey(root, explorer+group, registry.QUERY_VALUE)
	if err != nil {
		return "enabled"
	}
	defer key.Close()
	value, _, err := key.GetBinaryValue(name)
	if err == nil && len(value) > 0 && value[0]&1 == 1 {
		return "disabled"
	}
	return "enabled"
}

func services(context.Context) ([]Item, domain.Status) {
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT|windows.SC_MANAGER_ENUMERATE_SERVICE)
	if err != nil {
		return nil, domain.StatusOf(err, "services")
	}
	defer windows.CloseServiceHandle(manager)
	size := uint32(256 << 10)
	var buffer []uint64
	var needed, count uint32
	for range 4 {
		buffer = make([]uint64, size/8)
		err = windows.EnumServicesStatusEx(manager, windows.SC_ENUM_PROCESS_INFO, windows.SERVICE_WIN32, windows.SERVICE_STATE_ALL, (*byte)(unsafe.Pointer(&buffer[0])), size, &needed, &count, nil, nil)
		if err != windows.ERROR_MORE_DATA {
			break
		}
		size += needed + 64<<10
	}
	if err != nil {
		return nil, domain.StatusOf(err, "services")
	}
	items := make([]Item, 0, count)
	for _, row := range unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(unsafe.Pointer(&buffer[0])), count) {
		id := windows.UTF16PtrToString(row.ServiceName)
		items = append(items, Item{ID: id, Name: domain.Clean(windows.UTF16PtrToString(row.DisplayName)), State: serviceState(row.ServiceStatusProcess.CurrentState), Start: startType(id), Detail: id})
	}
	return items, domain.OK()
}

func serviceState(state uint32) string {
	switch state {
	case windows.SERVICE_RUNNING:
		return "running"
	case windows.SERVICE_STOPPED:
		return "stopped"
	case windows.SERVICE_PAUSED:
		return "paused"
	case windows.SERVICE_START_PENDING, windows.SERVICE_CONTINUE_PENDING:
		return "starting"
	}
	return "stopping"
}

func startType(id string) string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\`+id, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	value, _, err := key.GetIntegerValue("Start")
	if err != nil {
		return ""
	}
	return map[uint64]string{0: "boot", 1: "system", 2: "automatic", 3: "manual", 4: "disabled"}[value]
}

func tasks(context.Context) ([]Item, domain.Status) {
	var rows []struct {
		TaskName string
		TaskPath string
		State    uint8
	}
	err := wmi.QueryNamespace("SELECT TaskName, TaskPath, State FROM MSFT_ScheduledTask", &rows, `root\Microsoft\Windows\TaskScheduler`)
	if err != nil {
		return nil, domain.StatusOf(err, "scheduled tasks")
	}
	states := map[uint8]string{1: "disabled", 2: "queued", 3: "ready", 4: "running"}
	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, Item{ID: row.TaskPath + row.TaskName, Name: domain.Clean(row.TaskName), State: states[row.State], Start: "Schedule", Detail: domain.Clean(row.TaskPath)})
	}
	return items, domain.Status{State: domain.Partial, Detail: "Tasks that belong to other accounts are hidden without administrator access."}
}
