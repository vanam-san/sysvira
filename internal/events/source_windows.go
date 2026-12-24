package events

import (
	"context"
	"encoding/xml"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/vanam-san/sysvira/internal/domain"
)

var (
	wevtapi                  = windows.NewLazySystemDLL("wevtapi.dll")
	evtSubscribe             = wevtapi.NewProc("EvtSubscribe")
	evtNext                  = wevtapi.NewProc("EvtNext")
	evtRender                = wevtapi.NewProc("EvtRender")
	evtClose                 = wevtapi.NewProc("EvtClose")
	evtOpenPublisherMetadata = wevtapi.NewProc("EvtOpenPublisherMetadata")
	evtFormatMessage         = wevtapi.NewProc("EvtFormatMessage")

	kernel32                    = windows.NewLazySystemDLL("kernel32.dll")
	createMemoryNotification    = kernel32.NewProc("CreateMemoryResourceNotification")
	queryMemoryNotification     = kernel32.NewProc("QueryMemoryResourceNotification")
	cfgmgr32                    = windows.NewLazySystemDLL("cfgmgr32.dll")
	cmRegisterNotification      = cfgmgr32.NewProc("CM_Register_Notification")
	cmUnregisterNotification    = cfgmgr32.NewProc("CM_Unregister_Notification")
	powrprof                    = windows.NewLazySystemDLL("powrprof.dll")
	registerSuspendNotification = powrprof.NewProc("PowerRegisterSuspendResumeNotification")
	unregisterSuspend           = powrprof.NewProc("PowerUnregisterSuspendResumeNotification")

	user32            = windows.NewLazySystemDLL("user32.dll")
	registerClassEx   = user32.NewProc("RegisterClassExW")
	createWindowEx    = user32.NewProc("CreateWindowExW")
	destroyWindow     = user32.NewProc("DestroyWindow")
	defWindowProc     = user32.NewProc("DefWindowProcW")
	getMessage        = user32.NewProc("GetMessageW")
	dispatchMessage   = user32.NewProc("DispatchMessageW")
	postThreadMessage = user32.NewProc("PostThreadMessageW")
	wtsapi32          = windows.NewLazySystemDLL("wtsapi32.dll")
	registerSession   = wtsapi32.NewProc("WTSRegisterSessionNotification")
	unregisterSession = wtsapi32.NewProc("WTSUnRegisterSessionNotification")
)

// Watch starts every Windows source and returns immediately. Each source stops
// when ctx ends and reports its own status.
func Watch(ctx context.Context, hooks Hooks) {
	current.Store(&hooks)
	go watchLog(ctx, hooks)
	go watchMemory(ctx, hooks)
	go watchDevices(ctx, hooks)
	go watchPower(ctx, hooks)
	go watchSessions(ctx, hooks)
	go func() {
		hooks.Report("services", domain.OK())
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				hooks.Changed("services")
			}
		}
	}()
}

// current lets system callbacks, which can't carry Go values, reach the hooks.
var current hookValue

type hookValue struct {
	mu    sync.RWMutex
	hooks *Hooks
}

func (h *hookValue) Store(hooks *Hooks) { h.mu.Lock(); h.hooks = hooks; h.mu.Unlock() }

func (h *hookValue) Emit(event domain.Event) {
	h.mu.RLock()
	hooks := h.hooks
	h.mu.RUnlock()
	if hooks != nil {
		// Callbacks must return quickly or Windows can stall.
		go hooks.Emit(event)
	}
}

func watchLog(ctx context.Context, hooks Hooks) {
	signal, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		hooks.Report("log", domain.StatusOf(err, "the event log"))
		return
	}
	defer windows.CloseHandle(signal)
	query, _ := windows.UTF16PtrFromString("*[System[(Level=1 or Level=2 or Level=3)]]")
	var subscriptions []uintptr
	for _, channel := range []string{"System", "Application"} {
		name, _ := windows.UTF16PtrFromString(channel)
		const futureEvents = 1
		handle, _, callErr := evtSubscribe.Call(0, uintptr(signal), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(query)), 0, 0, 0, futureEvents)
		if handle == 0 {
			err = callErr
			continue
		}
		defer evtClose.Call(handle)
		subscriptions = append(subscriptions, handle)
	}
	switch len(subscriptions) {
	case 0:
		hooks.Report("log", domain.StatusOf(err, "the event log"))
		return
	case 1:
		hooks.Report("log", domain.Status{State: domain.Partial, Detail: "One of the System and Application logs couldn't be opened."})
	default:
		hooks.Report("log", domain.OK())
	}
	hooks.Report("security log", domain.Status{State: domain.Permission, Detail: "The Security log needs administrator rights and isn't read."})
	var limit limiter
	for ctx.Err() == nil {
		_, _ = windows.WaitForSingleObject(signal, 1000)
		for _, subscription := range subscriptions {
			for {
				var handles [16]uintptr
				var count uint32
				ok, _, _ := evtNext.Call(subscription, uintptr(len(handles)), uintptr(unsafe.Pointer(&handles[0])), 0, 0, uintptr(unsafe.Pointer(&count)))
				if ok == 0 || count == 0 {
					break
				}
				for _, handle := range handles[:count] {
					if event, ok := readLogEvent(handle); ok {
						limit.emit(hooks, event)
					}
					evtClose.Call(handle)
				}
			}
		}
	}
}

func readLogEvent(handle uintptr) (domain.Event, bool) {
	const eventXML = 1
	var used, properties uint32
	evtRender.Call(0, handle, eventXML, 0, 0, uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&properties)))
	if used == 0 || used > 1<<20 {
		return domain.Event{}, false
	}
	buffer := make([]uint16, used/2+1)
	if ok, _, _ := evtRender.Call(0, handle, eventXML, uintptr(used), uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&properties))); ok == 0 {
		return domain.Event{}, false
	}
	event, provider, ok := parseLogXML(windows.UTF16ToString(buffer))
	if !ok {
		return event, false
	}
	if message := formatMessage(handle, provider); message != "" {
		event.Detail = short(message, 400)
	}
	return event, true
}

func parseLogXML(text string) (domain.Event, string, bool) {
	var entry struct {
		System struct {
			Provider struct {
				Name string `xml:"Name,attr"`
			}
			EventID     int
			Level       int
			Channel     string
			TimeCreated struct {
				SystemTime string `xml:"SystemTime,attr"`
			}
			Execution struct {
				ProcessID int32 `xml:"ProcessID,attr"`
			}
		}
	}
	if xml.Unmarshal([]byte(text), &entry) != nil || entry.System.Provider.Name == "" {
		return domain.Event{}, "", false
	}
	severity := domain.Warning
	if entry.System.Level == 1 {
		severity = domain.Critical
	}
	kind := map[int]string{1: "a critical error", 2: "an error", 3: "a warning"}[entry.System.Level]
	at := int64(0)
	if created, err := time.Parse(time.RFC3339Nano, entry.System.TimeCreated.SystemTime); err == nil {
		at = created.UnixMilli()
	}
	name := strings.TrimPrefix(domain.Clean(entry.System.Provider.Name), "Microsoft-Windows-")
	return domain.Event{
		Time: at, Severity: severity, Category: "System log", Source: entry.System.Channel + " log", Kind: "system",
		Title: name + " logged " + kind, Detail: fmt.Sprintf("Event ID %d", entry.System.EventID), Target: name, PID: entry.System.Execution.ProcessID,
	}, entry.System.Provider.Name, true
}

func formatMessage(handle uintptr, provider string) string {
	name, err := windows.UTF16PtrFromString(provider)
	if err != nil {
		return ""
	}
	metadata, _, _ := evtOpenPublisherMetadata.Call(0, uintptr(unsafe.Pointer(name)), 0, 0, 0)
	if metadata == 0 {
		return ""
	}
	defer evtClose.Call(metadata)
	const messageEvent = 1
	buffer := make([]uint16, 8192)
	var used uint32
	if ok, _, _ := evtFormatMessage.Call(metadata, handle, 0, 0, 0, messageEvent, uintptr(len(buffer)), uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&used))); ok == 0 {
		return ""
	}
	return windows.UTF16ToString(buffer)
}

func watchMemory(ctx context.Context, hooks Hooks) {
	const lowMemory = 0
	handle, _, err := createMemoryNotification.Call(lowMemory)
	if handle == 0 {
		hooks.Report("memory", domain.StatusOf(err, "low-memory notices"))
		return
	}
	defer windows.CloseHandle(windows.Handle(handle))
	hooks.Report("memory", domain.OK())
	low := false
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		var state int32
		if ok, _, _ := queryMemoryNotification.Call(handle, uintptr(unsafe.Pointer(&state))); ok == 0 {
			continue
		}
		if state != 0 && !low {
			hooks.Emit(domain.Event{Severity: domain.Critical, Category: "Memory", Source: "Windows", Kind: "system", Title: "Windows is low on memory", Target: "Memory"})
		}
		low = state != 0
	}
}

var deviceCallback = sync.OnceValue(func() uintptr {
	return syscall.NewCallback(func(_, _ uintptr, action uintptr, data unsafe.Pointer, size uintptr) uintptr {
		const header = 24
		if action > 1 || size <= header {
			return 0
		}
		link := windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Add(data, header)), (size-header)/2))
		name, verb := deviceName(link), "connected"
		if action == 1 {
			verb = "disconnected"
		}
		current.Emit(domain.Event{Severity: domain.Info, Category: "Devices", Source: "Windows", Kind: "device", Title: name + " " + verb, Target: name})
		return 0
	})
})

// deviceName turns an interface link such as \\?\USB#VID_1234&PID_5678#1#{...}
// into the name Windows shows for the device.
func deviceName(link string) string {
	parts := strings.Split(strings.TrimPrefix(link, `\\?\`), "#")
	if len(parts) < 3 {
		return "USB device"
	}
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Enum\`+strings.Join(parts[:3], `\`), registry.QUERY_VALUE)
	if err != nil {
		return "USB device"
	}
	defer key.Close()
	for _, value := range []string{"FriendlyName", "DeviceDesc"} {
		if name, _, err := key.GetStringValue(value); err == nil {
			if index := strings.LastIndex(name, ";"); index >= 0 {
				name = name[index+1:]
			}
			if name = short(name, 80); name != "" {
				return name
			}
		}
	}
	return "USB device"
}

func watchDevices(ctx context.Context, hooks Hooks) {
	var filter struct {
		Size, Flags, Type, Reserved uint32
		Class                       windows.GUID
		_                           [384]byte
	}
	filter.Size = uint32(unsafe.Sizeof(filter))
	filter.Class = windows.GUID{Data1: 0xA5DCBF10, Data2: 0x6530, Data3: 0x11D2, Data4: [8]byte{0x90, 0x1F, 0x00, 0xC0, 0x4F, 0xB9, 0x51, 0xED}}
	var handle uintptr
	if code, _, _ := cmRegisterNotification.Call(uintptr(unsafe.Pointer(&filter)), 0, deviceCallback(), uintptr(unsafe.Pointer(&handle))); code != 0 {
		hooks.Report("devices", domain.Status{State: domain.Unavailable, Detail: "Windows refused device notices."})
		return
	}
	hooks.Report("devices", domain.OK())
	<-ctx.Done()
	cmUnregisterNotification.Call(handle)
}

var powerCallback = sync.OnceValue(func() uintptr {
	return syscall.NewCallback(func(_, kind, _ uintptr) uintptr {
		const suspend, resume = 4, 18
		if kind == suspend || kind == resume {
			current.Emit(powerEvent(kind == suspend, "Windows"))
		}
		return 0
	})
})

func watchPower(ctx context.Context, hooks Hooks) {
	parameters := struct{ Callback, Context uintptr }{powerCallback(), 0}
	var handle uintptr
	const useCallback = 2
	if code, _, _ := registerSuspendNotification.Call(useCallback, uintptr(unsafe.Pointer(&parameters)), uintptr(unsafe.Pointer(&handle))); code != 0 {
		hooks.Report("power", domain.Status{State: domain.Unavailable, Detail: "Windows refused sleep notices."})
		return
	}
	hooks.Report("power", domain.OK())
	<-ctx.Done()
	unregisterSuspend.Call(handle)
	runtime.KeepAlive(&parameters)
}

var sessionCallback = sync.OnceValue(func() uintptr {
	return syscall.NewCallback(func(window, message, wParam, lParam uintptr) uintptr {
		const sessionChange = 0x2B1
		if message == sessionChange {
			if title, ok := map[uintptr]string{5: "A user signed in", 6: "A user signed out", 7: "Screen locked", 8: "Screen unlocked"}[wParam]; ok {
				current.Emit(sessionEvent(title, "Windows"))
			}
			return 0
		}
		result, _, _ := defWindowProc.Call(window, message, wParam, lParam)
		return result
	})
})

// watchSessions uses an invisible message-only window because Windows sends
// lock and unlock notices only to windows.
func watchSessions(ctx context.Context, hooks Hooks) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	failed := domain.Status{State: domain.Unavailable, Detail: "Windows refused session notices."}
	name, _ := windows.UTF16PtrFromString("SysviraSessionWatcher")
	class := struct {
		Size, Style                        uint32
		Procedure                          uintptr
		ClassExtra, WindowExtra            int32
		Instance, Icon, Cursor, Background uintptr
		Menu, Name                         *uint16
		SmallIcon                          uintptr
	}{Procedure: sessionCallback(), Name: name}
	class.Size = uint32(unsafe.Sizeof(class))
	registerClassEx.Call(uintptr(unsafe.Pointer(&class)))
	const messageOnly = ^uintptr(2)
	window, _, _ := createWindowEx.Call(0, uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, messageOnly, 0, 0, 0)
	if window == 0 {
		hooks.Report("sessions", failed)
		return
	}
	defer destroyWindow.Call(window)
	if ok, _, _ := registerSession.Call(window, 0); ok == 0 {
		hooks.Report("sessions", failed)
		return
	}
	defer unregisterSession.Call(window)
	hooks.Report("sessions", domain.OK())
	thread := windows.GetCurrentThreadId()
	stop := context.AfterFunc(ctx, func() {
		const quit = 0x12
		postThreadMessage.Call(uintptr(thread), quit, 0, 0)
	})
	defer stop()
	var message struct {
		Window         uintptr
		Message        uint32
		WParam, LParam uintptr
		Time           uint32
		X, Y           int32
		Private        uint32
	}
	for {
		if result, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0); int32(result) <= 0 {
			return
		}
		dispatchMessage.Call(uintptr(unsafe.Pointer(&message)))
	}
}
