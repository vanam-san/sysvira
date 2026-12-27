package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/protocol"
)

// local tells the command line on this computer how to reach the hub. Only an
// administrator can read the file, and the token changes with every start.
type local struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

func (h *Hub) openLocal(listener net.Listener) error {
	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return errors.New("the hub needs a TCP port")
	}
	entry := local{address.Port, random(32)}
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	h.local = hash(entry.Token)
	return config.WriteFile(filepath.Join(h.options.Dir, localFile), data)
}

// Local talks to the hub that runs on this computer.
type Local struct {
	entry  local
	client *http.Client
}

func OpenLocal(dir string) (*Local, error) {
	data, err := os.ReadFile(filepath.Join(dir, localFile))
	switch {
	case errors.Is(err, os.ErrPermission):
		return nil, errors.New("only an administrator can manage the hub. Try again with sudo or in an administrator's terminal")
	case err != nil:
		return nil, errors.New("no hub is set up on this computer. Run: sysvira setup --hub")
	}
	l := &Local{}
	if err := json.Unmarshal(data, &l.entry); err != nil {
		return nil, errors.New("could not read how to reach the hub")
	}
	ca, err := openAuthority(dir)
	if err != nil {
		return nil, err
	}
	l.client = &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{TLSClientConfig: protocol.ClientTLS(ca.fingerprint(), nil)}}
	return l, nil
}

// Do sends one request to the hub's own interface.
func (l *Local) Do(ctx context.Context, method, path string, body, into any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, method, fmt.Sprintf("https://127.0.0.1:%d/api/%s", l.entry.Port, path), bytes.NewReader(data))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+l.entry.Token)
	response, err := l.client.Do(request)
	if err != nil {
		return errors.New("the hub isn't running. Start the service sysvira-hub")
	}
	defer response.Body.Close()
	limited := io.LimitReader(response.Body, 16<<20)
	if response.StatusCode >= 300 {
		var failure protocol.Failure
		if json.NewDecoder(limited).Decode(&failure) != nil || failure.Error == "" {
			failure.Error = fmt.Sprintf("the hub answered with status %d", response.StatusCode)
		}
		return errors.New(failure.Error)
	}
	if into == nil {
		return nil
	}
	return json.NewDecoder(limited).Decode(into)
}

// Fingerprint identifies this hub to people.
func (h *Hub) Fingerprint() string {
	sum := h.ca.fingerprint()
	return protocol.FormatFingerprint(sum[:])
}

// HasAdmin reports whether someone can already sign in and do everything.
func (h *Hub) HasAdmin(ctx context.Context) (bool, error) {
	list, err := h.people(ctx)
	for _, p := range list {
		if p.Role == Everything && p.Ready {
			return true, nil
		}
	}
	return false, err
}
