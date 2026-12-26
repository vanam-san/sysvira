// Command sysvira-web runs the engine with sample data inside a web page, for
// the live demo. It can't read the visitor's computer: the collector is always
// engine.Demo, and the page supplies made-up files for disk scans.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"syscall/js"
	"time"

	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/disk"
	"github.com/vanam-san/sysvira/internal/engine"
)

var version = "dev"

const (
	home    = "/home/sam"
	dataDir = "/tmp/sysvira"
)

func main() {
	settings := config.Defaults()
	settings.Path = dataDir + "/config.yaml"
	s := service{engine.New(engine.Options{Settings: settings, DataDir: dataDir, Collector: engine.NewDemo()})}
	// sysviraCall(name, arguments as JSON, resolve, reject)
	js.Global().Set("sysviraCall", js.FuncOf(func(_ js.Value, args []js.Value) any {
		go func() {
			result, err := s.call(args[0].String(), args[1].String())
			if err != nil {
				args[3].Invoke(err.Error())
				return
			}
			args[2].Invoke(string(result))
		}()
		return nil
	}))
	s.Start(context.Background())
	go saveEarlierScan()
	select {}
}

// service adds to the engine what the desktop app's service does with windows
// and dialogs. The other methods are the engine's own.
type service struct{ *engine.Engine }

func (service) Info() map[string]any {
	return map[string]any{"version": version, "system": "web", "demo": true, "home": home, "notifications": false}
}

func (s service) SaveSettings(settings config.Settings) (config.Settings, error) {
	return s.UpdateSettings(settings)
}

// ResolveHosts invents names, because a page can't look them up.
func (s service) ResolveHosts(addresses []string) map[string]string {
	names := map[string]string{}
	if s.Settings().ResolveHosts {
		for i, address := range addresses {
			names[address] = "host-" + strconv.Itoa(i+1) + ".example.com"
		}
	}
	return names
}

func (service) ChooseFolder() string { return home + "/Projects" }
func (service) ChooseFile() string   { return home + "/Projects/notes/index.md" }

type download struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// Export returns the same files as the desktop app, for the page to download.
func (s service) Export(ctx context.Context, kind string) (download, error) {
	var data []byte
	var err error
	name, extension := "sysvira-"+kind, ".json"
	switch kind {
	case "report-html", "report-json":
		report := s.Report(ctx, version)
		report.Arch = s.Overview(1).Host.Arch
		name = "sysvira-report"
		if kind == "report-html" {
			extension = ".html"
			data, err = report.HTML()
		} else {
			data, err = report.JSON()
		}
	case "scan":
		var export engine.ScanExport
		if export, err = s.ExportScan(); err == nil {
			data, err = json.MarshalIndent(export, "", "  ")
		}
	case "events":
		data, err = json.MarshalIndent(s.Timeline().Events, "", "  ")
	default:
		err = errors.New("unknown export")
	}
	return download{name + "-" + time.Now().Format("2006-01-02") + extension, string(data)}, err
}

var (
	contextType = reflect.TypeFor[context.Context]()
	errorType   = reflect.TypeFor[error]()
)

// call runs one method the way Wails does: arguments and results are JSON.
func (s service) call(name, arguments string) ([]byte, error) {
	method := reflect.ValueOf(s).MethodByName(name)
	if !method.IsValid() {
		return nil, errors.New("unknown method " + name)
	}
	var given []json.RawMessage
	if err := json.Unmarshal([]byte(arguments), &given); err != nil {
		return nil, err
	}
	var in []reflect.Value
	for i := range method.Type().NumIn() {
		kind := method.Type().In(i)
		if kind == contextType {
			in = append(in, reflect.ValueOf(context.Background()))
			continue
		}
		if len(given) == 0 {
			return nil, errors.New("missing argument for " + name)
		}
		value := reflect.New(kind)
		if err := json.Unmarshal(given[0], value.Interface()); err != nil {
			return nil, err
		}
		in, given = append(in, value.Elem()), given[1:]
	}
	var result any
	for _, out := range method.Call(in) {
		if out.Type() != errorType {
			result = out.Interface()
		} else if !out.IsNil() {
			return nil, out.Interface().(error)
		}
	}
	return json.Marshal(result)
}

// saveEarlierScan invents a scan from last week, so that a visitor's first scan
// of the home folder already has something to be compared with.
func saveEarlierScan() {
	scan, err := disk.New(home, disk.Options{})
	if err != nil || scan.Run(context.Background()) != nil {
		return
	}
	summary := scan.Summary(true)
	shrink := func(bytes uint64, folders ...string) {
		for _, folder := range folders {
			summary.Sizes[folder] -= min(bytes, summary.Sizes[folder])
		}
		summary.Bytes -= bytes
	}
	shrink(3<<30, "Downloads")
	shrink(400<<20, "Projects", "Projects/atlas", "Projects/atlas/data")
	delete(summary.Sizes, "Projects/render/textures")
	at := time.Now().Add(-7 * 24 * time.Hour).UnixMilli()
	summary.ID, summary.Time = strconv.FormatInt(at, 10), at
	_ = disk.History{Dir: dataDir + "/scans"}.Save(summary)
}
