// Package protocol defines what agents and the hub send each other.
//
// Agents always start the connection. The hub can only answer, and the only
// thing it can ask for is a list from the kinds below. There is no message
// that changes anything on an agent.
package protocol

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/vanam-san/sysvira/internal/apps"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/engine"
	"github.com/vanam-san/sysvira/internal/inventory"
	"github.com/vanam-san/sysvira/internal/monitor"
)

const (
	// Version changes when older programs can't understand newer messages.
	Version = 1

	DefaultPort = 8443
	// ReportEvery is how often an agent sends a reading.
	ReportEvery = 10 * time.Second
	// Backlog is how many readings an agent keeps while the hub is away.
	Backlog = int(time.Hour / ReportEvery)
	// MaxBatch bounds the readings in one report.
	MaxBatch = 60
	// WaitForRequest is how long the hub holds an agent's question open.
	WaitForRequest = 25 * time.Second
	// JoinLasts is how long a request waits for a person.
	JoinLasts = 24 * time.Hour

	PathJoin   = "/agent/v1/join"
	PathStatus = "/agent/v1/join/status"
	PathReport = "/agent/v1/report"
	PathNext   = "/agent/v1/next"
	PathAnswer = "/agent/v1/answer"
)

// Shares lists what an agent sends besides basic readings. The agent enforces
// it, so the hub can't get more by asking.
type Shares struct {
	Events      bool `json:"events"`
	Services    bool `json:"services"`
	Apps        bool `json:"apps"` // app and process names, without command lines
	Connections bool `json:"connections"`
	Containers  bool `json:"containers"`
}

// DefaultShares leaves out names that can say what a person is doing.
func DefaultShares() Shares { return Shares{Events: true, Services: true} }

// Names lists what is shared, for people.
func (s Shares) Names() []string {
	names := []string{"readings"}
	for _, item := range []struct {
		on   bool
		name string
	}{{s.Events, "events"}, {s.Services, "services"}, {s.Apps, "app names"}, {s.Connections, "connections"}, {s.Containers, "containers"}} {
		if item.on {
			names = append(names, item.name)
		}
	}
	return names
}

type JoinRequest struct {
	Version int    `json:"version"`
	Secret  string `json:"secret"`
	// Request is a PEM certificate request made with the agent's own key.
	Request string `json:"request"`
	Name    string `json:"name"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	App     string `json:"app"`
	Shares  Shares `json:"shares"`
}

type JoinResponse struct {
	ID    string `json:"id"`
	Token string `json:"token"` // proves later that this agent asked
	Code  string `json:"code"`  // must match on both sides
}

type StatusRequest struct {
	ID    string `json:"id"`
	Token string `json:"token"`
}

const (
	Waiting  = "waiting"
	Accepted = "accepted"
	Rejected = "rejected"
	Removed  = "removed"
	Expired  = "expired"
)

type StatusResponse struct {
	State       string `json:"state"`
	Certificate string `json:"certificate"`
}

// Reading is one sample. Nil means missing, which is never shown as zero.
type Reading struct {
	Time       int64      `json:"t"`
	CPU        *float64   `json:"cpu"`
	Memory     *float64   `json:"mem"` // bytes used
	Total      *float64   `json:"tot"` // bytes installed
	Down       *float64   `json:"dn"`
	Up         *float64   `json:"up"`
	Read       *float64   `json:"rd"`
	Write      *float64   `json:"wr"`
	GPU        *float64   `json:"gpu,omitempty"`
	Load       *float64   `json:"load,omitempty"`
	Hot        *float64   `json:"hot,omitempty"` // hottest sensor in °C
	Apps       []apps.App `json:"apps,omitempty"`
	Containers []apps.App `json:"con,omitempty"`
}

// Info is the latest state that isn't worth keeping as history.
type Info struct {
	Name       string                   `json:"name"`
	OS         string                   `json:"os"`
	Kernel     string                   `json:"kernel"`
	Arch       string                   `json:"arch"`
	System     string                   `json:"system"`
	App        string                   `json:"app"`
	Cores      int                      `json:"cores"`
	Uptime     *int64                   `json:"uptime"`
	Load       []float64                `json:"load"`
	Swap       *domain.Usage            `json:"swap"`
	Processes  *int                     `json:"processes"`
	Volumes    []engine.VolumeView      `json:"volumes"`
	Sensors    []monitor.Sensor         `json:"sensors"`
	GPUs       []monitor.GPU            `json:"gpus"`
	Battery    monitor.Battery          `json:"battery"`
	Disks      []monitor.DiskHealth     `json:"disks"`
	Interfaces []engine.InterfaceView   `json:"interfaces"`
	Services   *ServiceCount            `json:"services"`
	Statuses   map[string]domain.Status `json:"statuses"`
	Shares     Shares                   `json:"shares"`
}

type ServiceCount struct {
	Running int              `json:"running"`
	Total   int              `json:"total"`
	Failed  []inventory.Item `json:"failed"`
}

type Report struct {
	// Sent is the agent's clock, so the hub can correct a wrong one.
	Sent     int64          `json:"sent"`
	Info     Info           `json:"info"`
	Readings []Reading      `json:"readings"`
	Events   []domain.Event `json:"events"`
}

// Kinds of list the hub can ask for.
const (
	Processes   = "processes"
	Connections = "connections"
	Containers  = "containers"
	Services    = "services"
)

// Request asks an agent for one list. An empty ID means there is nothing to do.
type Request struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

type Answer struct {
	ID string `json:"id"`
	// Refused is set when the agent doesn't share this.
	Refused bool            `json:"refused"`
	Data    json.RawMessage `json:"data"`
}

// Inventory is the answer about services and startup.
type Inventory struct{ inventory.Inventory }

type ContainerList struct {
	Rows   []monitor.ContainerUse `json:"rows"`
	Status domain.Status          `json:"status"`
}

// Failure is the body of every error response.
type Failure struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

// Failure codes that a program acts on.
const (
	CodeRemoved = "removed"
	CodeKey     = "key"
	CodeBlocked = "blocked"
	CodeVersion = "version"
)

// Key is what a person copies from the hub to an agent.
type Key struct {
	Address string // host:port
	Secret  string
	Hub     [sha256.Size]byte // fingerprint of the hub's certificate authority
}

const (
	keyPrefix  = "svk_"
	secretSize = 16
)

var encoding = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

// Encode writes random bytes in letters and digits that are easy to copy.
func Encode(data []byte) string { return encoding.EncodeToString(data) }

func (k Key) String() string {
	secret, _ := encoding.DecodeString(k.Secret)
	return keyPrefix + k.Address + "_" + Encode(append(secret, k.Hub[:]...))
}

var ErrKey = errors.New("this isn't a Sysvira key. Copy the whole key from the hub, starting with svk_")

func ParseKey(text string) (Key, error) {
	text = strings.Join(strings.Fields(text), "")
	rest, ok := strings.CutPrefix(text, keyPrefix)
	at := strings.LastIndex(rest, "_")
	if !ok || at < 1 {
		return Key{}, ErrKey
	}
	data, err := encoding.DecodeString(strings.ToLower(rest[at+1:]))
	if err != nil || len(data) != secretSize+sha256.Size {
		return Key{}, ErrKey
	}
	key := Key{Address: rest[:at], Secret: Encode(data[:secretSize]), Hub: [sha256.Size]byte(data[secretSize:])}
	if err := CheckAddress(key.Address); err != nil {
		return Key{}, ErrKey
	}
	return key, nil
}

// CheckAddress accepts host:port.
func CheckAddress(address string) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || len(host) > 253 || strings.ContainsAny(host, " /_@?#%") {
		return errors.New("the address must look like hub.example.lan:8443")
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return errors.New("the port must be from 1 to 65535")
	}
	return nil
}

// Fingerprint identifies a certificate.
func Fingerprint(certificate *x509.Certificate) [sha256.Size]byte {
	return sha256.Sum256(certificate.Raw)
}

// FormatFingerprint writes a fingerprint in the form browsers show.
func FormatFingerprint(sum []byte) string {
	text := strings.ToUpper(hex.EncodeToString(sum))
	parts := make([]string, 0, len(sum))
	for i := 0; i < len(text); i += 2 {
		parts = append(parts, text[i:i+2])
	}
	return strings.Join(parts, ":")
}

var ErrIdentity = errors.New("this isn't the hub that made the key, so nothing was sent")

// ClientTLS trusts exactly one hub: the one whose authority has this
// fingerprint. The address isn't compared with the certificate, because the
// pinned authority signs only that hub and people may reach it by another name.
func ClientTLS(hub [sha256.Size]byte, own *tls.Certificate) *tls.Config {
	config := &tls.Config{
		MinVersion: tls.VersionTLS13,
		// The usual checks are replaced by the stricter one below.
		InsecureSkipVerify: true, //nolint:gosec
		VerifyConnection: func(state tls.ConnectionState) error {
			for _, certificate := range state.PeerCertificates {
				if Fingerprint(certificate) != hub {
					continue
				}
				roots := x509.NewCertPool()
				roots.AddCert(certificate)
				_, err := state.PeerCertificates[0].Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}})
				if err != nil {
					return ErrIdentity
				}
				return nil
			}
			return ErrIdentity
		},
	}
	if own != nil {
		config.Certificates = []tls.Certificate{*own}
	}
	return config
}

// List is how the command line writes shares.
func (s Shares) List() string {
	names := []string{}
	for _, item := range []struct {
		on   bool
		name string
	}{{s.Events, "events"}, {s.Services, "services"}, {s.Apps, "apps"}, {s.Connections, "connections"}, {s.Containers, "containers"}} {
		if item.on {
			names = append(names, item.name)
		}
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ",")
}
