package main

import (
	"net/http"
	"path/filepath"
	"testing"

	"github.com/vanam-san/sysvira/internal/hublink"
)

func TestHubNews(t *testing.T) {
	var news hubNews
	const first = `{"started":1,"notice":4,"notices":[{"id":4,"kind":"alert"}],"requests":[{"id":"a"}],"machines":[{"open":2},{"open":0}]}`
	if list, waiting := news.read(first); len(list) != 0 || waiting != 3 || news.last != 4 {
		t.Fatalf("old news was told: %v, waiting %d", list, waiting)
	}
	if list, _ := news.read(`{"started":1,"notice":5,"notices":[{"id":5,"kind":"request","title":"lab-03 wants to connect"}]}`); len(list) != 1 || list[0].Title == "" {
		t.Fatalf("news = %v", list)
	}
	if list, _ := news.read(`{"started":2,"notice":1,"notices":[{"id":1,"kind":"alert"}]}`); len(list) != 0 || news.last != 1 {
		t.Fatalf("a restarted hub repeated old news: %v", list)
	}
	if list, waiting := news.read("broken"); list != nil || waiting != 0 {
		t.Fatal("a broken answer was used")
	}
}

func TestSampleHubs(t *testing.T) {
	samples := &sampleHubs{dir: filepath.Join(t.TempDir(), "hub")}
	link := hublink.Open("", samples.transport)
	for address, want := range map[string]hublink.Answer{
		"offline.example.lan:8443": {Code: "offline"}, "changed.example.lan:8443": {Code: "identity"},
		"signin.example.lan:8443": {Status: http.StatusOK}, "next.example.lan:8443": {Status: http.StatusOK},
	} {
		if err := link.Trust(hublink.Connection{Address: address, Fingerprint: samplePrint}); err != nil {
			t.Fatal(err)
		}
		if got := link.Do(t.Context(), "GET", "session", ""); got.Status != want.Status || got.Code != want.Code {
			t.Errorf("%s: %+v", address, got)
		}
	}
}
