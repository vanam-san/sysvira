package setup

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
)

// Found is what every account on this computer may know about its hub, so the
// desktop app can connect without comparing fingerprints by hand. Only
// administrators can write it.
type Found struct {
	Address     string `json:"address"`     // for people and other machines
	Connect     string `json:"connect"`     // from this computer
	Fingerprint string `json:"fingerprint"` // of the hub's own authority
}

func (p Paths) found() string { return filepath.Join(p.Data, "hub.json") }

// PublishHub tells this computer's accounts how to reach the hub.
func PublishHub(address, listen, fingerprint string) error {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return errors.New("the address to listen on must look like :8443")
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	data, err := json.Marshal(Found{address, net.JoinHostPort(host, port), fingerprint})
	if err != nil {
		return err
	}
	path := Default().found()
	// A new file never keeps rights that someone gave the old one.
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("could not replace " + path)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return errors.New("could not write " + path)
	}
	return os.Chmod(path, 0o644)
}

// FindHub returns the hub that an administrator set up on this computer.
func FindHub() (Found, bool) {
	paths := Default()
	var found Found
	if trusted(paths.Data) != nil {
		return found, false
	}
	data, err := os.ReadFile(paths.found())
	if err != nil || json.Unmarshal(data, &found) != nil {
		return Found{}, false
	}
	return found, found.Connect != "" && found.Fingerprint != ""
}

func forgetFound() { _ = os.Remove(Default().found()) }
