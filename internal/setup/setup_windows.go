package setup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

func folder(id *windows.KNOWNFOLDERID, fallback string) string {
	if path, err := windows.KnownFolderPath(id, 0); err == nil {
		return path
	}
	return fallback
}

func Default() Paths {
	data := filepath.Join(folder(windows.FOLDERID_ProgramData, `C:\ProgramData`), "Sysvira")
	return Paths{Data: data, Program: filepath.Join(folder(windows.FOLDERID_ProgramFiles, `C:\Program Files`), "Sysvira", "sysvira.exe"), Status: filepath.Join(data, "agent-status.json"), Result: filepath.Join(data, "setup-result.txt")}
}

func IsAdmin() bool { return windows.GetCurrentProcessToken().IsElevated() }

func Available() error { return nil }

// Installed returns the program each installed service runs.
func Installed() map[Role]string {
	found := map[Role]string{}
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return found
	}
	defer func() { _ = windows.CloseServiceHandle(manager) }()
	for _, role := range Roles {
		name, _ := windows.UTF16PtrFromString(role.Service())
		handle, err := windows.OpenService(manager, name, windows.SERVICE_QUERY_CONFIG)
		if err != nil {
			continue
		}
		service := &mgr.Service{Name: role.Service(), Handle: handle}
		if config, err := service.Config(); err == nil {
			if args, err := windows.DecomposeCommandLine(config.BinaryPathName); err == nil && len(args) > 0 {
				found[role] = args[0]
			}
		}
		_ = service.Close()
	}
	return found
}

// InstallProgram copies the running program to Program Files, where only
// administrators can replace it. Windows locks the file of a running program, so
// the services pause meanwhile.
func InstallProgram(ctx context.Context) (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", errors.New("could not find this program's file")
	}
	target := Default().Program
	if strings.EqualFold(self, target) {
		return target, nil
	}
	var paused []Role
	for role := range Installed() {
		err := with(role, func(s *mgr.Service) error {
			status, err := s.Query()
			if err != nil || status.State == svc.Stopped {
				return err
			}
			paused = append(paused, role)
			return stop(ctx, s)
		})
		if err != nil {
			return "", err
		}
	}
	err = copyProgram(self, target)
	// Start the services again even when copying failed.
	for _, role := range paused {
		err = errors.Join(err, Start(ctx, role))
	}
	return target, err
}

func Prepare(context.Context) error { return nil }

// secure replaces a folder's permissions.
func secure(path, rules string) error {
	descriptor, err := windows.SecurityDescriptorFromString("O:BAD:PAI" + rules)
	if err != nil {
		return err
	}
	owner, _, err := descriptor.Owner()
	if err != nil {
		return err
	}
	acl, _, err := descriptor.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, owner, nil, acl, nil)
}

// trusted refuses a folder that an ordinary account made before setup ran.
func trusted(path string) error {
	// A link could lead setup to change the rights of another folder.
	if entry, err := os.Lstat(path); err == nil && !entry.IsDir() {
		return errors.New(path + " isn't a folder. Remove it and run setup again")
	}
	info, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
		return nil
	}
	if err != nil {
		return err
	}
	owner, _, err := info.Owner()
	if err != nil {
		return err
	}
	if !owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) && !owner.IsWellKnown(windows.WinLocalSystemSid) {
		return errors.New("the folder " + path + " belongs to another account. Look at what it holds, then remove it and run setup again")
	}
	return nil
}

const (
	systemAndAdmins = "(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	everyoneReads   = "(A;OICI;0x1200a9;;;BU)"
	// Other services share the hub's account and so own its files. Without this
	// an owner could always change the permissions.
	ownerReadsRights = "(A;OICI;RC;;;OW)"
)

func protectData() error {
	data := Default().Data
	if err := trusted(data); err != nil {
		return err
	}
	if err := os.MkdirAll(data, 0o700); err != nil {
		return err
	}
	return secure(data, systemAndAdmins+everyoneReads)
}

// WriteResult leaves an answer for the installer, which has fewer rights.
func WriteResult(text string) error {
	if err := protectData(); err != nil {
		return err
	}
	return os.WriteFile(Default().Result, []byte(text), 0o644)
}

// RemoveProgram deletes the services' copy, unless it's the running program.
func RemoveProgram() {
	if self, err := os.Executable(); err == nil && !strings.EqualFold(self, Default().Program) {
		_ = os.RemoveAll(filepath.Dir(Default().Program))
	}
}

// Elevate runs the service's program as an administrator, after Windows asked
// the person at the screen. It doesn't wait for the result.
func Elevate(_ context.Context, args ...string) error {
	program, ok := Installed()[Agent]
	if !ok {
		return errors.New("no agent is set up on this computer")
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(program)
	if err != nil {
		return err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(args))
	if err != nil {
		return err
	}
	if err := windows.ShellExecute(0, verb, file, line, nil, windows.SW_HIDE); err != nil {
		return errors.New("an administrator didn't approve the change")
	}
	return nil
}

// Protect limits a role's folder to administrators and its service.
func Protect(role Role) error {
	paths := Default()
	if err := protectData(); err != nil {
		return err
	}
	if err := trusted(paths.Dir(role)); err != nil {
		return err
	}
	if err := os.MkdirAll(paths.Dir(role), 0o700); err != nil {
		return err
	}
	rules := systemAndAdmins
	if role == Hub {
		// The identity exists only after its service does.
		if sid, _, _, err := windows.LookupSID("", `NT SERVICE\`+role.Service()); err == nil {
			rules += "(A;OICI;0x1301bf;;;" + sid.String() + ")" + ownerReadsRights
		}
	}
	return secure(paths.Dir(role), rules)
}

func connect() (*mgr.Mgr, error) {
	manager, err := mgr.Connect()
	if err != nil {
		return nil, ErrNotAdmin
	}
	return manager, nil
}

// Install creates or changes the service and starts it.
func Install(ctx context.Context, s Service, program string) error {
	manager, err := connect()
	if err != nil {
		return err
	}
	defer func() { _ = manager.Disconnect() }()
	config := mgr.Config{StartType: mgr.StartAutomatic, DelayedAutoStart: true, DisplayName: "Sysvira " + string(s.Role), Description: "Sends this computer's readings to a Sysvira hub."}
	if s.Role == Hub {
		// The hub faces the network, so it gets an account with few rights and
		// its own identity, which alone opens its folder. An account of its own
		// would leave a profile behind that Windows keeps locked.
		// The agent stays with the system account, which Windows needs to
		// measure traffic for each app.
		config.ServiceStartName, config.SidType = `NT AUTHORITY\LocalService`, windows.SERVICE_SID_TYPE_UNRESTRICTED
		config.Description = "Receives readings from Sysvira agents and shows them in Sysvira or a browser."
	}
	service, err := manager.OpenService(s.Role.Service())
	if err == nil {
		defer service.Close()
		if err := stop(ctx, service); err != nil {
			return err
		}
		config.ServiceType, config.ErrorControl = windows.SERVICE_WIN32_OWN_PROCESS, mgr.ErrorNormal
		config.BinaryPathName = windows.ComposeCommandLine(append([]string{program}, s.Args...))
		if err := service.UpdateConfig(config); err != nil {
			return fmt.Errorf("could not change the service: %w", err)
		}
	} else {
		service, err = manager.CreateService(s.Role.Service(), program, config, s.Args...)
		if err != nil {
			return fmt.Errorf("could not create the service: %w", err)
		}
		defer service.Close()
	}
	again := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 5 * time.Second}
	if err := service.SetRecoveryActions([]mgr.RecoveryAction{again, again, again}, 24*3600); err != nil {
		return err
	}
	if err := service.SetRecoveryActionsOnNonCrashFailures(true); err != nil {
		return err
	}
	if err := Protect(s.Role); err != nil {
		return fmt.Errorf("could not protect the %s's folder: %w", s.Role, err)
	}
	if err := service.Start(); err != nil {
		return fmt.Errorf("could not start the service: %w", err)
	}
	return waitFor(ctx, service, svc.Running)
}

func waitFor(ctx context.Context, service *mgr.Service, state svc.State) error {
	for range 150 {
		status, err := service.Query()
		if err != nil {
			return err
		}
		if status.State == state {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return errors.New("the service didn't answer in time")
}

// stop also waits for the program to end, because its file is locked until then.
func stop(ctx context.Context, service *mgr.Service) error {
	status, err := service.Query()
	if err != nil || status.State == svc.Stopped {
		return err
	}
	if process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, status.ProcessId); err == nil {
		defer func() {
			_, _ = windows.WaitForSingleObject(process, 10_000)
			_ = windows.CloseHandle(process)
		}()
	}
	if _, err := service.Control(svc.Stop); err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
		return err
	}
	return waitFor(ctx, service, svc.Stopped)
}

func with(role Role, work func(*mgr.Service) error) error {
	manager, err := connect()
	if err != nil {
		return err
	}
	defer func() { _ = manager.Disconnect() }()
	service, err := manager.OpenService(role.Service())
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil
	}
	if err != nil {
		return err
	}
	defer service.Close()
	return work(service)
}

func Stop(ctx context.Context, role Role) error {
	return with(role, func(s *mgr.Service) error { return stop(ctx, s) })
}

func Start(ctx context.Context, role Role) error {
	return with(role, func(s *mgr.Service) error {
		if err := s.Start(); err != nil {
			return err
		}
		return waitFor(ctx, s, svc.Running)
	})
}

// Remove deletes the service. Its data stays unless forget is true.
func Remove(ctx context.Context, role Role, forget bool) error {
	err := with(role, func(s *mgr.Service) error {
		if err := stop(ctx, s); err != nil {
			return err
		}
		return s.Delete()
	})
	if err != nil {
		return err
	}
	if role == Agent {
		_ = os.Remove(Default().Status)
	} else {
		CloseFirewall(ctx)
		forgetFound()
	}
	if forget {
		if err := os.RemoveAll(Default().Dir(role)); err != nil {
			return err
		}
		_ = os.Remove(Default().Result)
		_ = os.Remove(Default().Data) // only when it's empty
	}
	return nil
}

const firewallRule = "Sysvira hub"

func netsh(ctx context.Context, args ...string) error {
	path := filepath.Join(folder(windows.FOLDERID_System, `C:\Windows\System32`), "netsh.exe")
	return exec.CommandContext(ctx, path, append([]string{"advfirewall", "firewall"}, args...)...).Run()
}

// OpenFirewall lets private networks reach the hub's port.
func OpenFirewall(ctx context.Context, port int, program string) error {
	CloseFirewall(ctx)
	if netsh(ctx, "add", "rule", "name="+firewallRule, "dir=in", "action=allow", "protocol=TCP", "localport="+strconv.Itoa(port), "profile=private", "program="+program) != nil {
		return errors.New("could not add the firewall rule")
	}
	return nil
}

func CloseFirewall(ctx context.Context) {
	_ = netsh(ctx, "delete", "rule", "name="+firewallRule)
}

type handler struct {
	ctx  context.Context
	work func(context.Context) error
	err  error
}

func (h *handler) Execute(_ []string, requests <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- h.work(ctx) }()
	changes <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case h.err = <-done:
			changes <- svc.Status{State: svc.StopPending}
			if h.err != nil {
				return true, 1
			}
			return false, 0
		case request := <-requests:
			switch request.Cmd {
			case svc.Interrogate:
				changes <- request.CurrentStatus
			case svc.Stop, svc.Shutdown:
				changes <- svc.Status{State: svc.StopPending, WaitHint: 10_000}
				cancel()
			}
		}
	}
}

// RunService runs work as a Windows service, or directly in a terminal.
func RunService(ctx context.Context, role Role, work func(context.Context) error) error {
	service, err := svc.IsWindowsService()
	if err != nil {
		return err
	}
	if !service {
		return work(ctx)
	}
	h := &handler{ctx: ctx, work: work}
	if err := svc.Run(role.Service(), h); err != nil {
		return err
	}
	return h.err
}
