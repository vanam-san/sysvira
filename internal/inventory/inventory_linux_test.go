package inventory

import "testing"

func TestParseSystemd(t *testing.T) {
	items, _ := parseServices([]byte(`[{"unit":"a.service","load":"loaded","active":"failed","sub":"failed","description":"A"},{"unit":"b.service","load":"not-found","active":"inactive","sub":"dead","description":"B"}]`), []byte(`[{"unit_file":"a.service","state":"enabled"}]`))
	if len(items) != 1 || items[0].State != "failed" || items[0].Start != "enabled" {
		t.Fatalf("unexpected services: %+v", items)
	}
	timers, _ := parseTimers([]byte(`[{"next":1700000000000000,"unit":"x.timer","activates":"x.service"},{"next":null,"unit":"y.timer","activates":"y.service"}]`))
	if len(timers) != 2 || timers[0].Next != 1700000000000 || timers[1].State != "inactive" {
		t.Fatalf("unexpected timers: %+v", timers)
	}
}

func TestParseDesktop(t *testing.T) {
	item := parseDesktop("x.desktop", "Current user", "[Desktop Entry]\nName=Sync\nHidden=true\n[Desktop Action a]\nName=Other\n")
	if item.Name != "Sync" || item.State != "disabled" {
		t.Fatalf("unexpected entry: %+v", item)
	}
}
