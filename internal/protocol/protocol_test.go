package protocol

import (
	"strings"
	"testing"
)

func TestKeyRoundTrip(t *testing.T) {
	for _, address := range []string{"hub.example.lan:8443", "192.0.2.1:9000", "[2001:db8::1]:8443"} {
		key := Key{Address: address, Secret: Encode([]byte("0123456789abcdef")), Hub: [32]byte{1, 2, 3, 255}}
		text := key.String()
		// Terminals and chat programs wrap long lines.
		got, err := ParseKey(" " + text[:20] + "\n" + text[20:] + " ")
		if err != nil || got != key {
			t.Fatalf("ParseKey(%q) = %+v, %v", text, got, err)
		}
	}
}

func TestParseKeyRejects(t *testing.T) {
	good := Key{Address: "hub:8443", Secret: Encode([]byte("0123456789abcdef"))}.String()
	for _, bad := range []string{"", "svk_", "hub:8443", good[:len(good)-1], strings.Replace(good, "hub:8443", "hub", 1), strings.Replace(good, "hub:8443", "hub:0", 1), strings.Replace(good, "hub", "a/b", 1), strings.Replace(good, "svk", "xyz", 1)} {
		if _, err := ParseKey(bad); err == nil {
			t.Errorf("ParseKey(%q) worked", bad)
		}
	}
}
