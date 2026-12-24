package events

import (
	"testing"

	"github.com/vanam-san/sysvira/internal/domain"
)

func TestParseJournal(t *testing.T) {
	event, ok := parseJournal([]byte(`{"MESSAGE":"disk failed","PRIORITY":"2","SYSLOG_IDENTIFIER":"kernel","__REALTIME_TIMESTAMP":"1700000000000000"}`))
	if !ok || event.Severity != domain.Critical || event.Time != 1700000000000 || event.Title != "kernel reported a problem" {
		t.Fatalf("unexpected event: %+v", event)
	}
	if event, ok := parseJournal([]byte(`{"MESSAGE":[104,105],"PRIORITY":"4"}`)); !ok || event.Detail != "hi" {
		t.Fatalf("byte message = %+v", event)
	}
	if _, ok := parseJournal([]byte(`{"PRIORITY":"4"}`)); ok {
		t.Fatal("an entry without a message was accepted")
	}
}

func TestParseDeviceRemembersNames(t *testing.T) {
	names := map[string]string{}
	message := func(action string) []byte {
		return []byte(action + "@/x\x00ACTION=" + action + "\x00DEVPATH=/x\x00SUBSYSTEM=usb\x00DEVTYPE=usb_device")
	}
	added, _ := parseDevice(message("add"), names, func(string) string { return "Sample Keyboard\n" })
	removed, _ := parseDevice(message("remove"), names, func(string) string { return "" })
	if added.Title != "Sample Keyboard connected" || removed.Title != "Sample Keyboard disconnected" || len(names) != 0 {
		t.Fatalf("titles = %q, %q", added.Title, removed.Title)
	}
	if _, ok := parseDevice([]byte("ACTION=add\x00SUBSYSTEM=net"), names, nil); ok {
		t.Fatal("a network device was reported as USB")
	}
}

func TestParsePressure(t *testing.T) {
	if got := parsePressure("some avg10=23.50 avg60=1.00 avg300=0.00 total=5\nfull avg10=9.00"); got != 23.5 {
		t.Fatalf("pressure = %v", got)
	}
}
