package hub

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/vanam-san/sysvira/internal/apps"
	"github.com/vanam-san/sysvira/internal/protocol"
)

// Readings are kept at three levels. Each higher one is an average of the raw
// readings or of the level below.
const (
	levelRaw    = 0
	levelDetail = 1
	levelLong   = 2

	rawLasts   = 2 * time.Hour
	detailStep = 5 * time.Minute
	longStep   = time.Hour
	maxEvents  = 200_000
	// shownApps is how many apps a chart names before "Other".
	shownApps = 5
)

func insertSample(ctx context.Context, tx *sql.Tx, machine string, level int, reading protocol.Reading) error {
	data, err := json.Marshal(reading)
	if err != nil {
		return err
	}
	verb := "INSERT OR REPLACE"
	if level == levelRaw {
		verb = "INSERT OR IGNORE" // a repeated report changes nothing
	}
	_, err = tx.ExecContext(ctx, verb+" INTO samples (machine, level, time, data) VALUES (?, ?, ?, ?)", machine, level, reading.Time, data)
	return err
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func readSamples(ctx context.Context, db querier, machine string, level int, from, to int64) ([]protocol.Reading, error) {
	rows, err := db.QueryContext(ctx, "SELECT data FROM samples WHERE machine = ? AND level = ? AND time >= ? AND time < ? ORDER BY time", machine, level, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []protocol.Reading
	for rows.Next() {
		var data []byte
		var reading protocol.Reading
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &reading); err != nil {
			return nil, err
		}
		list = append(list, reading)
	}
	return list, rows.Err()
}

// saveReadings stores raw readings and refreshes the averages they belong to.
// Late readings from an agent that was cut off update old averages too.
func saveReadings(ctx context.Context, tx *sql.Tx, machine string, readings []protocol.Reading) error {
	details, longs := map[int64]bool{}, map[int64]bool{}
	for _, reading := range readings {
		if err := insertSample(ctx, tx, machine, levelRaw, reading); err != nil {
			return err
		}
		details[floor(reading.Time, detailStep)] = true
		longs[floor(reading.Time, longStep)] = true
	}
	for _, level := range []struct {
		from, to int
		step     time.Duration
		starts   map[int64]bool
	}{{levelRaw, levelDetail, detailStep, details}, {levelDetail, levelLong, longStep, longs}} {
		for start := range level.starts {
			list, err := readSamples(ctx, tx, machine, level.from, start, start+level.step.Milliseconds())
			if err != nil {
				return err
			}
			if err := insertSample(ctx, tx, machine, level.to, average(start, list)); err != nil {
				return err
			}
		}
	}
	return nil
}

func floor(at int64, step time.Duration) int64 { return at - at%step.Milliseconds() }

// mean skips missing values and stays missing when there are none.
type mean struct {
	sum   float64
	count int
}

func (m *mean) add(value *float64) {
	if value != nil {
		m.sum += *value
		m.count++
	}
}

func (m *mean) value() *float64 {
	if m.count == 0 {
		return nil
	}
	value := m.sum / float64(m.count)
	return &value
}

func average(at int64, list []protocol.Reading) protocol.Reading {
	result := protocol.Reading{Time: at}
	for _, field := range []func(*protocol.Reading) **float64{
		func(r *protocol.Reading) **float64 { return &r.CPU },
		func(r *protocol.Reading) **float64 { return &r.Memory },
		func(r *protocol.Reading) **float64 { return &r.Total },
		func(r *protocol.Reading) **float64 { return &r.Down },
		func(r *protocol.Reading) **float64 { return &r.Up },
		func(r *protocol.Reading) **float64 { return &r.Read },
		func(r *protocol.Reading) **float64 { return &r.Write },
		func(r *protocol.Reading) **float64 { return &r.GPU },
		func(r *protocol.Reading) **float64 { return &r.Load },
		func(r *protocol.Reading) **float64 { return &r.Hot },
	} {
		var m mean
		for i := range list {
			m.add(*field(&list[i]))
		}
		*field(&result) = m.value()
	}
	result.Apps = averageApps(list, func(r protocol.Reading) []apps.App { return r.Apps })
	result.Containers = averageApps(list, func(r protocol.Reading) []apps.App { return r.Containers })
	return result
}

var appFields = []func(*apps.App) **float64{
	func(a *apps.App) **float64 { return &a.CPU },
	func(a *apps.App) **float64 { return &a.Memory },
	func(a *apps.App) **float64 { return &a.Network },
	func(a *apps.App) **float64 { return &a.Disk },
}

// averageApps divides by the number of readings with a list, because an app
// that isn't in one of them was counted in its "Other".
func averageApps(list []protocol.Reading, from func(protocol.Reading) []apps.App) []apps.App {
	byName := map[string]*apps.App{}
	count := 0
	for _, reading := range list {
		items := from(reading)
		if len(items) > 0 {
			count++
		}
		for _, item := range items {
			total := byName[item.Name]
			if total == nil {
				total = &apps.App{Name: item.Name}
				byName[item.Name] = total
			}
			total.Processes = max(total.Processes, item.Processes)
			total.Connections = max(total.Connections, item.Connections)
			for _, field := range appFields {
				if value := *field(&item); value != nil {
					if *field(total) == nil {
						*field(total) = new(float64)
					}
					**field(total) += *value
				}
			}
		}
	}
	result := make([]apps.App, 0, len(byName))
	for _, total := range byName {
		for _, field := range appFields {
			if *field(total) != nil {
				**field(total) /= float64(count)
			}
		}
		result = append(result, *total)
	}
	slices.SortFunc(result, func(a, b apps.App) int { return strings.Compare(a.Name, b.Name) })
	// Short-lived programs would make long averages grow without end.
	if len(result) > 30 {
		result = apps.Top(result, apps.Totals{}, 6)
	}
	return result
}

// Ranges people can choose.
type span struct {
	length, step time.Duration
	level        int
}

var spans = map[string]span{
	"1h":  {time.Hour, protocol.ReportEvery, levelRaw},
	"24h": {24 * time.Hour, detailStep, levelDetail},
	"7d":  {7 * 24 * time.Hour, 30 * time.Minute, levelDetail},
	"30d": {30 * 24 * time.Hour, 2 * time.Hour, levelLong},
}

// History holds lists with one value per entry in Times. Null marks a gap.
type History struct {
	Times      []int64    `json:"times"`
	CPU        []*float64 `json:"cpu"`
	Memory     []*float64 `json:"memory"`
	Total      *float64   `json:"total"`
	Down       []*float64 `json:"down"`
	Up         []*float64 `json:"up"`
	Read       []*float64 `json:"read"`
	Write      []*float64 `json:"write"`
	Apps       []Layer    `json:"apps"`
	Containers []Layer    `json:"containers"`
}

// Layer is one app's band in every stacked chart. "Other" is always last.
type Layer struct {
	Name    string     `json:"name"`
	CPU     []*float64 `json:"cpu"`
	Memory  []*float64 `json:"memory"`
	Network []*float64 `json:"network"`
	Disk    []*float64 `json:"disk"`
}

// readHistory returns a machine's history. only picks one app by name.
func readHistory(ctx context.Context, db *sql.DB, machine string, s span, only string, now time.Time) (History, error) {
	step := s.step.Milliseconds()
	end := floor(now.UnixMilli(), s.step) + step
	start := end - s.length.Milliseconds()
	list, err := readSamples(ctx, db, machine, s.level, start, end)
	if err != nil {
		return History{}, err
	}
	count := int(s.length / s.step)
	buckets := make([][]protocol.Reading, count)
	for _, reading := range list {
		i := int((reading.Time - start) / step)
		buckets[i] = append(buckets[i], reading)
	}
	points := make([]protocol.Reading, count)
	for i, bucket := range buckets {
		at := start + int64(i)*step
		if len(bucket) == 1 {
			points[i] = bucket[0]
			points[i].Time = at
		} else {
			points[i] = average(at, bucket)
		}
		// Reports drift a little, so a single empty slot isn't a gap.
		if s.level == levelRaw && len(bucket) == 0 && i > 0 && i < count-1 && len(buckets[i-1]) > 0 && (len(buckets[i+1]) > 0 || i == count-2) {
			points[i] = points[i-1]
			points[i].Time = at
		}
	}
	// The newest slot fills up while people watch.
	for len(points) > 0 && points[len(points)-1].CPU == nil && points[len(points)-1].Memory == nil && len(points) > count-2 {
		points = points[:len(points)-1]
	}
	view := History{Times: []int64{}, CPU: []*float64{}, Memory: []*float64{}, Down: []*float64{}, Up: []*float64{}, Read: []*float64{}, Write: []*float64{}}
	for _, p := range points {
		view.Times = append(view.Times, p.Time)
		view.CPU, view.Memory = append(view.CPU, p.CPU), append(view.Memory, p.Memory)
		view.Down, view.Up = append(view.Down, p.Down), append(view.Up, p.Up)
		view.Read, view.Write = append(view.Read, p.Read), append(view.Write, p.Write)
		if p.Total != nil {
			view.Total = p.Total
		}
	}
	view.Apps = layers(points, only, func(r protocol.Reading) []apps.App { return r.Apps })
	view.Containers = layers(points, only, func(r protocol.Reading) []apps.App { return r.Containers })
	return view, nil
}

// layers picks the apps that matter most over the whole range, so a band keeps
// its place and colour from start to end.
func layers(points []protocol.Reading, only string, from func(protocol.Reading) []apps.App) []Layer {
	whole := averageApps(points, from)
	if len(whole) == 0 {
		return []Layer{}
	}
	// Each reading counts by its share, so memory in bytes can't outweigh CPU.
	var totals [4]float64
	for _, app := range whole {
		for i, field := range appFields {
			if v := *field(&app); v != nil {
				totals[i] += *v
			}
		}
	}
	score := func(app apps.App) float64 {
		sum := 0.0
		for i, field := range appFields {
			if v := *field(&app); v != nil && totals[i] > 0 {
				sum += *v / totals[i]
			}
		}
		return sum
	}
	named := slices.DeleteFunc(whole, func(a apps.App) bool { return a.Name == apps.Other || only != "" && a.Name != only })
	slices.SortStableFunc(named, func(a, b apps.App) int {
		if x, y := score(a), score(b); x > y {
			return -1
		} else if x < y {
			return 1
		}
		return 0
	})
	named = named[:min(len(named), shownApps)]
	index := map[string]int{}
	result := make([]Layer, 0, len(named)+1)
	for i, app := range named {
		index[app.Name] = i
		result = append(result, Layer{Name: app.Name})
	}
	if only == "" {
		result = append(result, Layer{Name: apps.Other})
	}
	for _, point := range points {
		items := from(point)
		sums := make([]apps.App, len(result))
		for _, item := range items {
			i, ok := index[item.Name]
			if !ok {
				if only != "" {
					continue
				}
				i = len(result) - 1
			}
			for _, field := range appFields {
				if v := *field(&item); v != nil {
					if *field(&sums[i]) == nil {
						*field(&sums[i]) = new(float64)
					}
					**field(&sums[i]) += *v
				}
			}
		}
		for i := range result {
			// An app that wasn't running used nothing. Without any list the
			// reading is missing.
			for _, field := range appFields {
				if len(items) > 0 && *field(&sums[i]) == nil && known(items, field) {
					*field(&sums[i]) = new(float64)
				}
			}
			layer := &result[i]
			layer.CPU, layer.Memory = append(layer.CPU, sums[i].CPU), append(layer.Memory, sums[i].Memory)
			layer.Network, layer.Disk = append(layer.Network, sums[i].Network), append(layer.Disk, sums[i].Disk)
		}
	}
	return result
}

func known(items []apps.App, field func(*apps.App) **float64) bool {
	return slices.ContainsFunc(items, func(a apps.App) bool { return *field(&a) != nil })
}
