package monitor

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestParseStatHandlesBracketsInNames(t *testing.T) {
	stat, err := parseStat([]byte("42 (a) b (c) S 7 1 1 0 -1 0 0 0 0 0 150 50 0 0 20 0 3 0 1000 9999 25 0"))
	if err != nil || stat.name != "a) b (c" || stat.parent != 7 || stat.cpu != 2 || stat.threads != 3 || stat.start != 1000 {
		t.Fatalf("parseStat() = %+v, %v", stat, err)
	}
	if _, err := parseStat([]byte("42 (short) S")); err == nil {
		t.Fatal("expected an error for a short line")
	}
}

func TestWhoUsesFindsThisProcess(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "open file"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	users, _ := WhoUses(context.Background(), file.Name())
	for _, user := range users {
		if int(user.PID) == os.Getpid() {
			return
		}
	}
	t.Fatalf("this process is missing from %+v", users)
}

func TestParseWireless(t *testing.T) {
	got := parseWireless("Inter-| sta-|   Quality\n face | tus | link level noise\n wlan0: 0000   35.  -60.  -256  0 0\n")
	if len(got) != 1 || got[0].Interface != "wlan0" || got[0].Signal != 50 {
		t.Fatalf("unexpected Wi-Fi: %+v", got)
	}
}
