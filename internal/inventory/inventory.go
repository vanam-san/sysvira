// Package inventory lists startup apps, services and scheduled tasks. It never
// changes them.
package inventory

import (
	"context"
	"sort"
	"strings"

	"github.com/vanam-san/sysvira/internal/domain"
)

// Item is one startup app, service or scheduled task.
type Item struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	State  string `json:"state"`
	Start  string `json:"start"`
	Detail string `json:"detail"`
	Next   int64  `json:"next"`
}

type Group struct {
	Items  []Item        `json:"items"`
	Status domain.Status `json:"status"`
}

type Inventory struct {
	Startup  Group `json:"startup"`
	Services Group `json:"services"`
	Tasks    Group `json:"tasks"`
}

func Read(ctx context.Context) Inventory {
	return Inventory{Startup: group(startup(ctx)), Services: group(services(ctx)), Tasks: group(tasks(ctx))}
}

// Services lists services only, for change detection.
func Services(ctx context.Context) Group { return group(services(ctx)) }

func group(items []Item, status domain.Status) Group {
	if items == nil {
		items = []Item{}
	}
	sort.SliceStable(items, func(i, j int) bool { return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name) })
	return Group{items, status}
}
