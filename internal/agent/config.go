// Package agent sends this computer's readings to a hub that a person chose.
// It always starts the connection and never carries out changes for the hub.
package agent

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/protocol"
)

const (
	configFile = "agent.json"
	keyFile    = "agent-key.pem"
)

// Config is what the agent remembers. Token proves that this agent asked, so
// the file is only readable by the service.
type Config struct {
	Hub         string          `json:"hub"`
	Authority   [32]byte        `json:"authority"`
	ID          string          `json:"id"`
	Token       string          `json:"token"`
	Code        string          `json:"code"`
	State       string          `json:"state"`
	Certificate string          `json:"certificate"`
	Name        string          `json:"name"`
	Shares      protocol.Shares `json:"shares"`
	Asked       int64           `json:"asked"`
	Decided     int64           `json:"decided"`
}

var ErrNotSetUp = errors.New("this computer isn't connected to a hub. Run: sysvira setup --agent")

func Load(dir string) (Config, error) {
	var c Config
	data, err := os.ReadFile(filepath.Join(dir, configFile))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return c, ErrNotSetUp
	case errors.Is(err, os.ErrPermission):
		return c, errors.New("only an administrator can read the agent's settings")
	case err != nil || json.Unmarshal(data, &c) != nil:
		return c, errors.New("the agent's settings are damaged. Run: sysvira setup --agent")
	}
	return c, nil
}

func (c Config) save(dir string) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFile(filepath.Join(dir, configFile), data)
}

// SetShares changes what is shared. A running agent reads it when it restarts.
func SetShares(dir string, shares protocol.Shares) error {
	c, err := Load(dir)
	if err != nil {
		return err
	}
	c.Shares = shares
	return c.save(dir)
}

// Disconnect forgets the hub. The key stays, so a hub that blocked this
// computer still recognizes it.
func Disconnect(dir string) error {
	err := os.Remove(filepath.Join(dir, configFile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("could not remove the agent's settings")
	}
	return nil
}

func ownKey(dir string) (*ecdsa.PrivateKey, error) {
	path := filepath.Join(dir, keyFile)
	data, err := os.ReadFile(path)
	if err == nil {
		block, _ := pem.Decode(data)
		if block != nil {
			if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
				if key, ok := key.(*ecdsa.PrivateKey); ok {
					return key, nil
				}
			}
		}
		return nil, errors.New("the agent's key file is damaged")
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("could not read the agent's key file")
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return key, config.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw}))
}

func (c Config) certificate(dir string) (*tls.Certificate, error) {
	key, err := ownKey(dir)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode([]byte(c.Certificate))
	if block == nil {
		return nil, errors.New("the hub sent an unusable certificate")
	}
	return &tls.Certificate{Certificate: [][]byte{block.Bytes}, PrivateKey: key}, nil
}

// Status is what other programs on this computer may see.
type Status struct {
	State    string          `json:"state"` // waiting, connected, retrying, rejected, removed or expired
	Hub      string          `json:"hub"`
	Name     string          `json:"name"`
	Code     string          `json:"code"`
	Shares   protocol.Shares `json:"shares"`
	Accepted int64           `json:"accepted"`
	LastSent int64           `json:"lastSent"`
	Queued   int             `json:"queued"`
	Events   int             `json:"events"`
	Retry    int64           `json:"retry"`
	Reason   string          `json:"reason"`
	Updated  int64           `json:"updated"`
}

// Running is false when the service stopped without saying so.
func (s Status) Running(now time.Time) bool {
	return now.UnixMilli()-s.Updated < (90 * time.Second).Milliseconds()
}

func ReadStatus(path string) (Status, error) {
	var s Status
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, ErrNotSetUp
	}
	if err != nil || json.Unmarshal(data, &s) != nil {
		return s, errors.New("could not read the agent's status")
	}
	return s, nil
}
