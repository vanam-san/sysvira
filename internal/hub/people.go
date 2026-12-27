package hub

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Role says what a person may do. Each role includes the ones before it.
type Role string

const (
	See         Role = "see"
	Acknowledge Role = "acknowledge"
	Everything  Role = "everything"
)

func (r Role) rank() int {
	switch r {
	case See:
		return 1
	case Acknowledge:
		return 2
	case Everything:
		return 3
	}
	return 0
}

const (
	cookieName    = "__Host-sysvira"
	sessionLasts  = 14 * 24 * time.Hour
	linkLasts     = 48 * time.Hour
	hashRounds    = 600_000
	shortPassword = 12
	maxPeople     = 100
)

type Person struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Role  Role   `json:"role"`
	Ready bool   `json:"ready"` // has chosen a password
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	key, err := pbkdf2.Key(sha256.New, password, salt, hashRounds, 32)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", hashRounds, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

func checkPassword(password, stored string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	rounds, err1 := strconv.Atoi(parts[1])
	salt, err2 := base64.RawStdEncoding.DecodeString(parts[2])
	want, err3 := base64.RawStdEncoding.DecodeString(parts[3])
	if err1 != nil || err2 != nil || err3 != nil || rounds < 1 || len(want) != 32 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, rounds, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

// noPassword takes as long to check as a real one, so an unknown name can't be
// told from a wrong password.
var noPassword = "pbkdf2-sha256$600000$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func CheckNewPassword(password string) error {
	switch n := utf8.RuneCountInString(password); {
	case n < shortPassword:
		return refuse(http.StatusBadRequest, "", "use at least 12 characters")
	case len(password) > 1000:
		return refuse(http.StatusBadRequest, "", "this password is too long")
	}
	return nil
}

func checkName(name string) (string, error) {
	name = strings.TrimSpace(short(name))
	if name == "" || utf8.RuneCountInString(name) > 60 {
		return "", refuse(http.StatusBadRequest, "", "enter a name of up to 60 characters")
	}
	return name, nil
}

// SetAdmin creates a person who can do everything, or gives them a new
// password. It is for setup on the hub's own computer.
func (h *Hub) SetAdmin(ctx context.Context, name, password string) error {
	name, err := checkName(name)
	if err != nil {
		return err
	}
	if err := CheckNewPassword(password); err != nil {
		return err
	}
	stored, err := hashPassword(password)
	if err != nil {
		return err
	}
	if _, err := h.db.ExecContext(ctx, "INSERT INTO people (name, role, password, created) VALUES (?, ?, ?, ?) ON CONFLICT (name) DO UPDATE SET role = excluded.role, password = excluded.password, link = ''", name, Everything, stored, time.Now().UnixMilli()); err != nil {
		return err
	}
	_, err = h.db.ExecContext(ctx, "DELETE FROM sessions WHERE person = (SELECT id FROM people WHERE name = ?)", name)
	return err
}

func (h *Hub) people(ctx context.Context) ([]Person, error) {
	rows, err := h.db.QueryContext(ctx, "SELECT id, name, role, password <> '' FROM people ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Person{}
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.ID, &p.Name, &p.Role, &p.Ready); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

func (h *Hub) handleLogin(w http.ResponseWriter, r *http.Request, _ Person) (any, error) {
	var given struct{ Name, Password string }
	if err := decode(w, r, 8<<10, &given); err != nil {
		return nil, err
	}
	wrong := refuse(http.StatusForbidden, "", "the name or password is wrong")
	// Slow down guesses from one address and guesses for one name.
	if !h.logins.allow("from "+remoteAddress(r)) || !h.logins.allow("name "+strings.ToLower(short(given.Name))) {
		return nil, refuse(http.StatusTooManyRequests, "", "too many tries. Wait a minute")
	}
	var id int64
	var stored string
	err := h.db.QueryRowContext(r.Context(), "SELECT id, password FROM people WHERE name = ?", strings.TrimSpace(given.Name)).Scan(&id, &stored)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if stored == "" {
		id, stored = 0, noPassword
	}
	select {
	case h.hashing <- struct{}{}:
	case <-r.Context().Done():
		return nil, r.Context().Err()
	}
	ok := len(given.Password) <= 1000 && checkPassword(given.Password, stored)
	<-h.hashing
	if !ok || id == 0 {
		return nil, wrong
	}
	return nil, h.startSession(w, r, id)
}

func (h *Hub) startSession(w http.ResponseWriter, r *http.Request, person int64) error {
	token, until := random(32), time.Now().Add(sessionLasts)
	if _, err := h.db.ExecContext(r.Context(), "INSERT INTO sessions (hash, person, until) VALUES (?, ?, ?)", hash(token), person, until.UnixMilli()); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", Expires: until, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	return nil
}

func (h *Hub) handleLogout(w http.ResponseWriter, r *http.Request, _ Person) (any, error) {
	if cookie, err := r.Cookie(cookieName); err == nil {
		if _, err := h.db.ExecContext(r.Context(), "DELETE FROM sessions WHERE hash = ?", hash(cookie.Value)); err != nil {
			return nil, err
		}
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	return nil, nil
}

// who returns the person behind a request, or false.
func (h *Hub) who(r *http.Request) (Person, bool) {
	if h.options.Demo {
		return Person{ID: 1, Name: "admin", Role: Everything, Ready: true}, true
	}
	if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		ip := net.ParseIP(remoteAddress(r))
		if ip != nil && ip.IsLoopback() && subtle.ConstantTimeCompare([]byte(hash(token)), []byte(h.local)) == 1 {
			return Person{Name: "the command line", Role: Everything, Ready: true}, true
		}
		return Person{}, false
	}
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return Person{}, false
	}
	var p Person
	err = h.db.QueryRowContext(r.Context(), "SELECT p.id, p.name, p.role FROM sessions s JOIN people p ON p.id = s.person WHERE s.hash = ? AND s.until > ?", hash(cookie.Value), time.Now().UnixMilli()).Scan(&p.ID, &p.Name, &p.Role)
	return p, err == nil
}

// newLink lets a person choose a password once. The token is in the part of
// the address that browsers don't send, so it stays out of logs.
func (h *Hub) newLink(ctx context.Context, id int64) (string, error) {
	token := random(32)
	result, err := h.db.ExecContext(ctx, "UPDATE people SET link = ?, link_until = ? WHERE id = ?", hash(token), time.Now().Add(linkLasts).UnixMilli(), id)
	if err != nil {
		return "", err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return "", refuse(http.StatusNotFound, "", "this person doesn't exist")
	}
	return "https://" + h.Settings().Address + "/#welcome=" + token, nil
}

// handleWelcome checks a link and, with a password, uses it.
func (h *Hub) handleWelcome(w http.ResponseWriter, r *http.Request, _ Person) (any, error) {
	var given struct{ Link, Password string }
	if err := decode(w, r, 8<<10, &given); err != nil {
		return nil, err
	}
	if !h.logins.allow("link " + remoteAddress(r)) {
		return nil, refuse(http.StatusTooManyRequests, "", "too many tries. Wait a minute")
	}
	var p Person
	err := h.db.QueryRowContext(r.Context(), "SELECT id, name, role FROM people WHERE link = ? AND link_until > ?", hash(given.Link), time.Now().UnixMilli()).Scan(&p.ID, &p.Name, &p.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, refuse(http.StatusForbidden, "", "this link was already used or has expired. Ask for a new one")
	}
	if err != nil || given.Password == "" {
		return p, err
	}
	if err := CheckNewPassword(given.Password); err != nil {
		return nil, err
	}
	stored, err := hashPassword(given.Password)
	if err != nil {
		return nil, err
	}
	// Repeating the condition makes sure that only one of two requests wins.
	result, err := h.db.ExecContext(r.Context(), "UPDATE people SET password = ?, link = '' WHERE id = ? AND link = ?", stored, p.ID, hash(given.Link))
	if err != nil {
		return nil, err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return nil, refuse(http.StatusForbidden, "", "this link was already used")
	}
	if _, err := h.db.ExecContext(r.Context(), "DELETE FROM sessions WHERE person = ?", p.ID); err != nil {
		return nil, err
	}
	return p, h.startSession(w, r, p.ID)
}

func (h *Hub) handleAddPerson(w http.ResponseWriter, r *http.Request, _ Person) (any, error) {
	var given struct {
		Name string
		Role Role
	}
	if err := decode(w, r, 8<<10, &given); err != nil {
		return nil, err
	}
	name, err := checkName(given.Name)
	if err != nil {
		return nil, err
	}
	if given.Role.rank() == 0 {
		return nil, refuse(http.StatusBadRequest, "", "choose what this person can do")
	}
	list, err := h.people(r.Context())
	if err != nil {
		return nil, err
	}
	for _, p := range list {
		if strings.EqualFold(p.Name, name) {
			return nil, refuse(http.StatusConflict, "", "someone already has this name")
		}
	}
	if len(list) >= maxPeople {
		return nil, refuse(http.StatusConflict, "", "this hub can't have more people")
	}
	result, err := h.db.ExecContext(r.Context(), "INSERT INTO people (name, role, created) VALUES (?, ?, ?)", name, given.Role, time.Now().UnixMilli())
	if err != nil {
		return nil, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}
	link, err := h.newLink(r.Context(), id)
	return map[string]string{"link": link}, err
}

func (h *Hub) handlePersonLink(_ http.ResponseWriter, r *http.Request, _ Person) (any, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return nil, refuse(http.StatusNotFound, "", "this person doesn't exist")
	}
	link, err := h.newLink(r.Context(), id)
	return map[string]string{"link": link}, err
}

func (h *Hub) handleRemovePerson(_ http.ResponseWriter, r *http.Request, by Person) (any, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return nil, refuse(http.StatusNotFound, "", "this person doesn't exist")
	}
	if id == by.ID {
		return nil, refuse(http.StatusConflict, "", "you can't remove yourself")
	}
	// Someone must stay able to run the hub.
	result, err := h.db.ExecContext(r.Context(), "DELETE FROM people WHERE id = ? AND (role <> ? OR (SELECT count(*) FROM people WHERE role = ? AND password <> '') > 1)", id, Everything, Everything)
	if err != nil {
		return nil, err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return nil, refuse(http.StatusConflict, "", "the hub needs someone who can do everything")
	}
	return nil, nil
}
