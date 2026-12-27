// Package hublink connects the desktop app to one hub. It checks the hub's
// identity at every connection and keeps the sign-in in memory only.
package hublink

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/protocol"
)

const (
	dialLasts    = 5 * time.Second
	requestLasts = 45 * time.Second // a question to a slow agent takes a while
	maxAnswer    = 16 << 20
)

// Connection is a hub that a person trusted, or one they are asked about.
type Connection struct {
	Address     string `json:"address"`
	Fingerprint string `json:"fingerprint"`
}

// Answer is what the hub said. Status 0 means that nothing came back, and Code
// then says why: "none", "offline" or "identity".
type Answer struct {
	Status int    `json:"status"`
	Code   string `json:"code"`
	Body   string `json:"body"`
}

// Transport carries requests to one hub.
type Transport func(Connection) (http.RoundTripper, error)

type Client struct {
	path      string
	transport Transport

	mu   sync.RWMutex
	conn Connection
	http *http.Client
}

// Open reads the saved hub, if there is one. An empty path saves nothing. A nil
// transport uses the network.
func Open(path string, transport Transport) *Client {
	if transport == nil {
		transport = pinned
	}
	c := &Client{path: path, transport: transport}
	if path == "" {
		return c
	}
	var saved Connection
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &saved) == nil {
		_ = c.use(saved)
	}
	return c
}

func pinned(conn Connection) (http.RoundTripper, error) {
	hub, err := parseFingerprint(conn.Fingerprint)
	if err != nil {
		return nil, err
	}
	return &http.Transport{
		DialContext:         (&net.Dialer{Timeout: dialLasts}).DialContext,
		TLSHandshakeTimeout: dialLasts,
		TLSClientConfig:     protocol.ClientTLS(hub, nil),
		MaxIdleConns:        8,
		IdleConnTimeout:     time.Minute,
	}, nil
}

func parseFingerprint(text string) (sum [sha256.Size]byte, err error) {
	data, err := hex.DecodeString(strings.ReplaceAll(text, ":", ""))
	if err != nil || len(data) != len(sum) {
		return sum, errors.New("the fingerprint is damaged")
	}
	return [sha256.Size]byte(data), nil
}

// Address accepts what people type, such as https://hub.example.lan/ or a name
// without a port.
func Address(text string) (string, error) {
	text = strings.ToLower(strings.TrimSpace(text))
	text = strings.TrimSuffix(strings.TrimPrefix(text, "https://"), "/")
	if _, _, err := net.SplitHostPort(text); err != nil {
		text = net.JoinHostPort(strings.Trim(text, "[]"), strconv.Itoa(protocol.DefaultPort))
	}
	return text, protocol.CheckAddress(text)
}

func (c *Client) use(conn Connection) error {
	if err := protocol.CheckAddress(conn.Address); err != nil {
		return err
	}
	transport, err := c.transport(conn)
	if err != nil {
		return err
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.conn = conn
	c.http = &http.Client{Transport: transport, Jar: jar, Timeout: requestLasts, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return nil
}

func (c *Client) Connection() Connection {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.conn
}

// Look asks a hub who it is, for a person to compare. It sends nothing else.
func Look(ctx context.Context, address string) (Connection, error) {
	address, err := Address(address)
	if err != nil {
		return Connection{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*dialLasts)
	defer cancel()
	dialer := &tls.Dialer{Config: &tls.Config{
		MinVersion: tls.VersionTLS13,
		// A person compares the fingerprint before anything is sent.
		InsecureSkipVerify: true, //nolint:gosec
	}}
	raw, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return Connection{}, errors.New("nothing answers at " + address)
	}
	defer raw.Close()
	secured, ok := raw.(*tls.Conn)
	if !ok {
		return Connection{}, errors.New("nothing answers at " + address)
	}
	for _, certificate := range secured.ConnectionState().PeerCertificates {
		if !certificate.IsCA || certificate.Subject.CommonName != "Sysvira hub" {
			continue
		}
		sum := protocol.Fingerprint(certificate)
		if protocol.ClientTLS(sum, nil).VerifyConnection(secured.ConnectionState()) == nil {
			return Connection{address, protocol.FormatFingerprint(sum[:])}, nil
		}
	}
	return Connection{}, errors.New("what answers at " + address + " isn't a Sysvira hub")
}

// Trust connects to a hub after a person agreed, and remembers it.
func (c *Client) Trust(conn Connection) error {
	if err := c.use(conn); err != nil {
		return err
	}
	if c.path == "" {
		return nil
	}
	data, err := json.Marshal(conn)
	if err != nil {
		return err
	}
	return config.WriteFile(c.path, data)
}

// Forget signs out and removes the saved hub.
func (c *Client) Forget(ctx context.Context) error {
	c.SignOut(ctx)
	c.mu.Lock()
	c.conn, c.http = Connection{}, nil
	c.mu.Unlock()
	if c.path == "" {
		return nil
	}
	if err := os.Remove(c.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("could not remove the saved hub")
	}
	return nil
}

// SignedIn reports whether the hub gave this app a session.
func (c *Client) SignedIn() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.http != nil && len(c.http.Jar.Cookies(&url.URL{Scheme: "https", Host: c.conn.Address, Path: "/"})) > 0
}

// SignOut ends the session on the hub, so nobody can use it later.
func (c *Client) SignOut(ctx context.Context) {
	if c.SignedIn() {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		c.Do(ctx, http.MethodPost, "logout", "{}")
	}
}

// Do sends one request to the hub's own interface.
func (c *Client) Do(ctx context.Context, method, target, body string) Answer {
	c.mu.RLock()
	conn, client := c.conn, c.http
	c.mu.RUnlock()
	if client == nil {
		return failed("none", "no hub is connected")
	}
	link, err := url.Parse("https://" + conn.Address + "/api/" + target)
	if err != nil || link.Host != conn.Address || link.User != nil || !strings.HasPrefix(link.Path, "/api/") || path.Clean(link.Path) != link.Path {
		return failed("", "this doesn't exist")
	}
	request, err := http.NewRequestWithContext(ctx, method, link.String(), bytes.NewReader([]byte(body)))
	if err != nil {
		return failed("", "this doesn't exist")
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if errors.Is(err, protocol.ErrIdentity) {
		return failed("identity", "another computer answered at the hub's address, so nothing was sent")
	}
	if err != nil {
		return failed("offline", "the hub isn't answering")
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer+1))
	if err != nil {
		return failed("offline", "the hub isn't answering")
	}
	if len(data) > maxAnswer || !json.Valid(data) {
		return failed("", "the hub's answer can't be read")
	}
	return Answer{Status: response.StatusCode, Body: string(data)}
}

func failed(code, message string) Answer {
	data, _ := json.Marshal(protocol.Failure{Error: message, Code: code})
	return Answer{Code: code, Body: string(data)}
}
