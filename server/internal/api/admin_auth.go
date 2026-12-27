package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"football/internal/game"
	"golang.org/x/crypto/bcrypt"
)

type AdminOptions struct{ Username, Password, WebDir, DrawAccess string }

var errAdminDisabled = errors.New("admin disabled")

type adminSession struct {
	Expires  time.Time
	Operator string
	Version  uint64
}
type adminAuth struct {
	mu                 sync.Mutex
	enabled            bool
	operator           string
	username, password [32]byte
	sessions           map[[32]byte]adminSession
	now                func() time.Time
	service            *game.Service
}

func validAdminConfigUsername(username string) bool {
	if username == "" || !utf8.ValidString(username) || strings.TrimSpace(username) == "" || utf8.RuneCountInString(username) > 64 {
		return false
	}
	for _, r := range username {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
func newAdminAuth(o AdminOptions) *adminAuth {
	return &adminAuth{enabled: o.Password != "" && validAdminConfigUsername(o.Username), operator: o.Username, username: sha256.Sum256([]byte(o.Username)), password: sha256.Sum256([]byte(o.Password)), sessions: map[[32]byte]adminSession{}, now: time.Now}
}
func (a *adminAuth) login(username, password string) (string, error) {
	if !a.enabled {
		return "", errAdminDisabled
	}
	u, p := sha256.Sum256([]byte(username)), sha256.Sum256([]byte(password))
	ok := subtle.ConstantTimeCompare(u[:], a.username[:]) == 1 && subtle.ConstantTimeCompare(p[:], a.password[:]) == 1
	var version uint64
	if !ok && a.service != nil && !strings.EqualFold(username, strings.TrimSpace(a.operator)) && len(password) <= 72 {
		d, hashes, err := a.service.AdminDirectory()
		if err == nil {
			for _, v := range d.Accounts {
				if v.Username == username && v.Enabled {
					if h := hashes[username]; h != "" && bcrypt.CompareHashAndPassword([]byte(h), []byte(password)) == nil {
						ok = true
						version = v.Version
						break
					}
				}
			}
		}
	}
	if !ok {
		return "", game.ErrUnauthorized
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw[:])
	sum := sha256.Sum256([]byte(token))
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	for k, v := range a.sessions {
		if !v.Expires.After(now) {
			delete(a.sessions, k)
		}
	}
	a.sessions[sum] = adminSession{Expires: now.Add(8 * time.Hour), Operator: username, Version: version}

	return token, nil
}
func (a *adminAuth) authenticate(token string) bool { _, ok := a.session(token); return ok }
func (a *adminAuth) session(token string) (adminSession, bool) {
	if !a.enabled || len(token) != 64 {
		return adminSession{}, false
	}
	sum := sha256.Sum256([]byte(token))
	a.mu.Lock()
	defer a.mu.Unlock()
	v, ok := a.sessions[sum]
	if !ok {
		return v, false
	}
	if !v.Expires.After(a.now()) {
		delete(a.sessions, sum)
		return adminSession{}, false
	}
	return v, true
}

func (a *adminAuth) logout(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.sessions, sha256.Sum256([]byte(token)))
}
