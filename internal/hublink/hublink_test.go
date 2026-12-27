package hublink

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vanam-san/sysvira/internal/hub"
	"github.com/vanam-san/sysvira/internal/protocol"
)

const password = "correct horse battery"

// serve runs a real hub on this computer.
func serve(t *testing.T, address string) (string, *hub.Hub, func()) {
	t.Helper()
	h, err := hub.Open(hub.Options{Dir: t.TempDir(), Version: "2.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.SetAdmin(t.Context(), "admin", password); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = h.Serve(ctx, listener); close(done) }()
	stop := func() { cancel(); <-done; _ = h.Close() }
	return listener.Addr().String(), h, stop
}

func signIn(t *testing.T, c *Client) {
	t.Helper()
	data, _ := json.Marshal(map[string]string{"name": "admin", "password": password})
	if a := c.Do(t.Context(), "POST", "login", string(data)); a.Status != http.StatusOK {
		t.Fatalf("sign in: %+v", a)
	}
}

func TestConnectSignInAndForget(t *testing.T) {
	address, h, stop := serve(t, "127.0.0.1:0")
	defer stop()
	path := filepath.Join(t.TempDir(), "hub.json")
	c := Open(path, nil)
	if a := c.Do(t.Context(), "GET", "session", ""); a.Code != "none" {
		t.Fatalf("without a hub: %+v", a)
	}
	seen, err := Look(t.Context(), "https://"+address+"/")
	if err != nil || seen.Fingerprint != h.Fingerprint() || seen.Address != address {
		t.Fatalf("Look = %+v, %v", seen, err)
	}
	if err := c.Trust(seen); err != nil {
		t.Fatal(err)
	}
	if a := c.Do(t.Context(), "GET", "state", ""); a.Status != http.StatusUnauthorized || c.SignedIn() {
		t.Fatalf("before signing in: %+v", a)
	}
	signIn(t, c)
	if a := c.Do(t.Context(), "GET", "state?after=0", ""); a.Status != http.StatusOK || !c.SignedIn() {
		t.Fatalf("after signing in: %+v", a)
	}
	// The hub is remembered. The sign-in and the password aren't.
	saved, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(saved), password) {
		t.Fatalf("saved %q, %v", saved, err)
	}
	again := Open(path, nil)
	if again.Connection() != seen || again.SignedIn() {
		t.Fatalf("after a restart: %+v, signed in %v", again.Connection(), again.SignedIn())
	}
	if err := c.Forget(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) || c.Connection().Address != "" || c.SignedIn() {
		t.Fatal("the hub wasn't forgotten")
	}
}

func TestSignOutEndsTheSessionOnTheHub(t *testing.T) {
	address, h, stop := serve(t, "127.0.0.1:0")
	defer stop()
	c := Open("", nil)
	if err := c.Trust(Connection{address, h.Fingerprint()}); err != nil {
		t.Fatal(err)
	}
	signIn(t, c)
	c.SignOut(t.Context())
	if c.SignedIn() {
		t.Fatal("still signed in")
	}
	if a := c.Do(t.Context(), "GET", "state", ""); a.Status != http.StatusUnauthorized {
		t.Fatalf("after signing out: %+v", a)
	}
}

func TestAnotherHubGetsNothing(t *testing.T) {
	address, h, stop := serve(t, "127.0.0.1:0")
	c := Open("", nil)
	if err := c.Trust(Connection{address, h.Fingerprint()}); err != nil {
		t.Fatal(err)
	}
	signIn(t, c)
	stop()
	if a := c.Do(t.Context(), "GET", "state", ""); a.Status != 0 || a.Code != "offline" {
		t.Fatalf("a hub that stopped: %+v", a)
	}
	// Another hub takes over the address.
	var other func()
	for range 50 {
		listener, err := net.Listen("tcp", address)
		if err == nil {
			_ = listener.Close()
			_, _, other = serve(t, address)
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if other == nil {
		t.Skip("the port didn't become free")
	}
	defer other()
	if a := c.Do(t.Context(), "GET", "state", ""); a.Status != 0 || a.Code != "identity" {
		t.Fatalf("another hub: %+v", a)
	}
}

func TestLookRefusesOtherServers(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	if _, err := Look(t.Context(), server.Listener.Addr().String()); err == nil || !strings.Contains(err.Error(), "isn't a Sysvira hub") {
		t.Fatalf("err = %v", err)
	}
}

func TestRequestsStayInsideTheInterface(t *testing.T) {
	asked := ""
	c := Open("", func(Connection) (http.RoundTripper, error) {
		return tripper(func(r *http.Request) (*http.Response, error) {
			asked = r.URL.Host + r.URL.Path
			w := httptest.NewRecorder()
			w.WriteHeader(http.StatusFound)
			_, _ = w.WriteString("{}")
			w.Header().Set("Location", "https://elsewhere.example/")
			return w.Result(), nil
		}), nil
	})
	if err := c.Trust(Connection{"hub.example:8443", ""}); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"../assets/x", "a/../../x", "machines/%2e%2e/%2e%2e/x", "/x"} {
		if a := c.Do(t.Context(), "GET", target, ""); a.Status != 0 || asked != "" {
			t.Errorf("%q reached %q: %+v", target, asked, a)
		}
	}
	// A redirect isn't followed.
	if a := c.Do(t.Context(), "GET", "state", ""); a.Status != http.StatusFound || asked != "hub.example:8443/api/state" {
		t.Errorf("asked %q: %+v", asked, a)
	}
}

type tripper func(*http.Request) (*http.Response, error)

func (f tripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAddress(t *testing.T) {
	for given, want := range map[string]string{"Hub.Example.lan": "hub.example.lan:8443", " https://hub.example.lan:9000/ ": "hub.example.lan:9000", "192.0.2.4": "192.0.2.4:8443", "[2001:db8::4]:9000": "[2001:db8::4]:9000", "2001:db8::4": "[2001:db8::4]:8443"} {
		if got, err := Address(given); err != nil || got != want {
			t.Errorf("Address(%q) = %q, %v", given, got, err)
		}
	}
	for _, bad := range []string{"", "a b", "hub.example/path", "user@hub.example"} {
		if got, err := Address(bad); err == nil {
			t.Errorf("Address(%q) = %q", bad, got)
		}
	}
	if protocol.DefaultPort != 8443 {
		t.Error("the default port changed")
	}
}
