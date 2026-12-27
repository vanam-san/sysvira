package hub

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // the database driver, written in Go

	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/protocol"
)

// schema is applied step by step. Add new steps at the end and never change
// an old one, because hubs in use have already run it.
var schema = []string{`
CREATE TABLE settings (id INTEGER PRIMARY KEY CHECK (id = 1), data TEXT NOT NULL);
CREATE TABLE people (
	id INTEGER PRIMARY KEY, name TEXT NOT NULL COLLATE NOCASE UNIQUE, role TEXT NOT NULL,
	password TEXT NOT NULL DEFAULT '', link TEXT NOT NULL DEFAULT '', link_until INTEGER NOT NULL DEFAULT 0, created INTEGER NOT NULL
);
CREATE TABLE sessions (
	hash TEXT PRIMARY KEY, person INTEGER NOT NULL REFERENCES people(id) ON DELETE CASCADE, until INTEGER NOT NULL
) WITHOUT ROWID;
CREATE TABLE keys (
	id INTEGER PRIMARY KEY, name TEXT NOT NULL, hash TEXT NOT NULL UNIQUE, hint TEXT NOT NULL, uses INTEGER NOT NULL, used INTEGER NOT NULL DEFAULT 0,
	until INTEGER NOT NULL, ask INTEGER NOT NULL, revoked INTEGER NOT NULL DEFAULT 0, created INTEGER NOT NULL, created_by TEXT NOT NULL
);
CREATE TABLE machines (
	id TEXT PRIMARY KEY, name TEXT NOT NULL, os TEXT NOT NULL, arch TEXT NOT NULL, app TEXT NOT NULL, address TEXT NOT NULL,
	state TEXT NOT NULL, public_key TEXT NOT NULL UNIQUE, request TEXT NOT NULL, certificate TEXT NOT NULL DEFAULT '', token TEXT NOT NULL, code TEXT NOT NULL,
	key_name TEXT NOT NULL, asked INTEGER NOT NULL, decided INTEGER NOT NULL DEFAULT 0, decided_by TEXT NOT NULL DEFAULT '',
	seen INTEGER NOT NULL DEFAULT 0, shares TEXT NOT NULL, info TEXT NOT NULL DEFAULT '', rules TEXT NOT NULL DEFAULT ''
) WITHOUT ROWID;
CREATE TABLE samples (
	machine TEXT NOT NULL REFERENCES machines(id) ON DELETE CASCADE, level INTEGER NOT NULL, time INTEGER NOT NULL, data BLOB NOT NULL,
	PRIMARY KEY (machine, level, time)
) WITHOUT ROWID;
CREATE TABLE events (
	id INTEGER PRIMARY KEY, machine TEXT NOT NULL REFERENCES machines(id) ON DELETE CASCADE, time INTEGER NOT NULL, severity TEXT NOT NULL, data TEXT NOT NULL,
	origin TEXT NOT NULL, UNIQUE (machine, origin)
);
CREATE INDEX events_by_time ON events (time);
CREATE INDEX events_by_machine ON events (machine, time);
`}

func openStore(dir string) (*sql.DB, error) {
	path := filepath.Join(dir, "hub.db")
	// Create the file first, so it is never readable by other accounts.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, errors.New("could not open the hub's database")
	}
	_ = file.Close()
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return errors.New("could not open the hub's database")
	}
	defer func() { _ = tx.Rollback() }()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > len(schema) {
		return errors.New("this database was made by a newer Sysvira. Install that version again")
	}
	for i := version; i < len(schema); i++ {
		if _, err := tx.Exec(schema[i]); err != nil {
			return fmt.Errorf("could not prepare the hub's database: %w", err)
		}
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", len(schema))); err != nil {
		return err
	}
	return tx.Commit()
}

// Settings belong to the whole hub.
type Settings struct {
	Address string `json:"address"` // host:port that agents and browsers use
	// AskHours is how long a request waits for a person.
	AskHours int `json:"askHours"`
	// DetailDays keeps 5-minute readings and LongDays keeps hourly ones.
	DetailDays int `json:"detailDays"`
	LongDays   int `json:"longDays"`
	// ReminderMinutes repeats notifications about open alerts. Zero is never.
	ReminderMinutes int `json:"reminderMinutes"`
	// SettleSeconds is how long a reading must be normal before its alert ends.
	SettleSeconds int                    `json:"settleSeconds"`
	Rules         map[string]config.Rule `json:"rules"`
}

func defaultRules() map[string]config.Rule {
	return map[string]config.Rule{
		"high_cpu": {Enabled: true, Notify: true, Threshold: 90, Critical: 98, Seconds: 300},
		"high_mem": {Enabled: true, Notify: true, Threshold: 90, Critical: 97, Seconds: 30},
		"disk":     {Enabled: true, Notify: true, Threshold: 90, Critical: 97},
		"battery":  {Enabled: false, Notify: false, Threshold: 20, Critical: 10},
		"offline":  {Enabled: true, Notify: true, Seconds: 120},
		"service":  {Enabled: true, Notify: true},
		"health":   {Enabled: true, Notify: true},
	}
}

func (s Settings) normalize() Settings {
	limit := func(value *int, low, high int) { *value = min(max(*value, low), high) }
	limit(&s.AskHours, 1, 24*7)
	limit(&s.DetailDays, 7, 90)
	limit(&s.LongDays, 31, 3650)
	limit(&s.ReminderMinutes, 0, 24*60)
	limit(&s.SettleSeconds, 0, 3600)
	s.Rules = config.CheckRules(s.Rules, defaultRules())
	return s
}

func loadSettings(db *sql.DB) (Settings, error) {
	s := Settings{Address: fmt.Sprintf("localhost:%d", protocol.DefaultPort), AskHours: 24, DetailDays: 7, LongDays: 365, ReminderMinutes: 60, SettleSeconds: 60}
	var text string
	err := db.QueryRow("SELECT data FROM settings").Scan(&text)
	if err == nil {
		err = json.Unmarshal([]byte(text), &s)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return s, errors.New("could not read the hub's settings")
	}
	return s.normalize(), nil
}

func saveSettings(db *sql.DB, s Settings) error {
	data, err := json.Marshal(s)
	if err == nil {
		_, err = db.Exec("INSERT INTO settings (id, data) VALUES (1, ?) ON CONFLICT (id) DO UPDATE SET data = excluded.data", string(data))
	}
	if err != nil {
		return errors.New("could not save the settings")
	}
	return nil
}

// machine is one row of the machines table.
type machine struct {
	ID, Name, OS, Arch, App, Address, State, PublicKey, Request, Certificate, Token, Code, KeyName string
	Asked, Decided, Seen                                                                           int64
	DecidedBy                                                                                      string
	Shares                                                                                         protocol.Shares
	Info                                                                                           protocol.Info
	Rules                                                                                          map[string]config.Rule
}

const machineColumns = "id, name, os, arch, app, address, state, public_key, request, certificate, token, code, key_name, asked, decided, decided_by, seen, shares, info, rules"

func scanMachine(row interface{ Scan(...any) error }) (machine, error) {
	var m machine
	var shares, info, rules string
	err := row.Scan(&m.ID, &m.Name, &m.OS, &m.Arch, &m.App, &m.Address, &m.State, &m.PublicKey, &m.Request, &m.Certificate, &m.Token, &m.Code, &m.KeyName, &m.Asked, &m.Decided, &m.DecidedBy, &m.Seen, &shares, &info, &rules)
	if err != nil {
		return m, err
	}
	for _, part := range []struct {
		text string
		into any
	}{{shares, &m.Shares}, {info, &m.Info}, {rules, &m.Rules}} {
		if part.text != "" {
			if err := json.Unmarshal([]byte(part.text), part.into); err != nil {
				return m, err
			}
		}
	}
	return m, nil
}

func loadMachines(db *sql.DB) ([]machine, error) {
	rows, err := db.Query("SELECT " + machineColumns + " FROM machines")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []machine
	for rows.Next() {
		m, err := scanMachine(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func insertMachine(ctx context.Context, tx *sql.Tx, m machine) error {
	shares, err := json.Marshal(m.Shares)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO machines (id, name, os, arch, app, address, state, public_key, request, token, code, key_name, asked, shares) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.Name, m.OS, m.Arch, m.App, m.Address, m.State, m.PublicKey, m.Request, m.Token, m.Code, m.KeyName, m.Asked, string(shares))
	return err
}

// tidy deletes old readings, events, keys and sessions.
func tidy(ctx context.Context, db *sql.DB, s Settings, now time.Time) error {
	ago := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	day := 24 * time.Hour
	for _, step := range []struct {
		query string
		args  []any
	}{
		{"DELETE FROM samples WHERE level = ? AND time < ?", []any{levelRaw, ago(rawLasts)}},
		{"DELETE FROM samples WHERE level = ? AND time < ?", []any{levelDetail, ago(time.Duration(s.DetailDays+1) * day)}},
		{"DELETE FROM samples WHERE level = ? AND time < ?", []any{levelLong, ago(time.Duration(s.LongDays) * day)}},
		{"DELETE FROM events WHERE time < ?", []any{ago(90 * day)}},
		{"DELETE FROM events WHERE id <= (SELECT max(id) FROM events) - ?", []any{maxEvents}},
		{"DELETE FROM keys WHERE until < ?", []any{ago(7 * day)}},
		{"DELETE FROM sessions WHERE until < ?", []any{now.UnixMilli()}},
	} {
		if _, err := db.ExecContext(ctx, step.query, step.args...); err != nil {
			return err
		}
	}
	return nil
}
