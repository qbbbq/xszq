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
)

type AdminOptions struct{ Username, Password, WebDir, DrawAccess string }

var errAdminDisabled = errors.New("admin disabled")

type adminAuth struct {
	mu                 sync.Mutex
	enabled            bool
	operator           string
	username, password [32]byte
	sessions           map[[32]byte]time.Time
	now                func() time.Time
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

func newAdminAuth(options AdminOptions) *adminAuth {
	enabled := options.Password != "" && validAdminConfigUsername(options.Username)
	return &adminAuth{enabled: enabled, operator: options.Username, username: sha256.Sum256([]byte(options.Username)), password: sha256.Sum256([]byte(options.Password)), sessions: make(map[[32]byte]time.Time), now: time.Now}
}

func (a *adminAuth) login(username, password string) (string, error) {
	if !a.enabled {
		return "", errAdminDisabled
	}
	u, p := sha256.Sum256([]byte(username)), sha256.Sum256([]byte(password))
	validUser := subtle.ConstantTimeCompare(u[:], a.username[:])
	validPass := subtle.ConstantTimeCompare(p[:], a.password[:])
	if validUser&validPass != 1 {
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
	for key, expires := range a.sessions {
		if !expires.After(now) {
			delete(a.sessions, key)
		}
	}
	a.sessions[sum] = now.Add(8 * time.Hour)
	return token, nil
}

func (a *adminAuth) authenticate(token string) bool {
	if !a.enabled || len(token) != 64 {
		return false
	}
	sum := sha256.Sum256([]byte(token))
	a.mu.Lock()
	defer a.mu.Unlock()
	expires, ok := a.sessions[sum]
	if !ok {
		return false
	}
	if !expires.After(a.now()) {
		delete(a.sessions, sum)
		return false
	}
	return true
}

func (a *adminAuth) logout(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.sessions, sha256.Sum256([]byte(token)))
}
