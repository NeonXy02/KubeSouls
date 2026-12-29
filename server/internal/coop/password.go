package coop

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

// The parameters that OWASP suggests for Argon2id. The server has 256 MiB, so
// only one hash runs at a time.
const (
	argonTime   = 2
	argonMemory = 19 * 1024 // KiB
	argonLanes  = 1
)

const (
	minPassword = 8
	maxPassword = 128
)

var hashing sync.Mutex

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hashing.Lock()
	defer hashing.Unlock()
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonLanes, 32)
	enc := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonLanes, enc(salt), enc(key)), nil
}

func checkPassword(hash, password string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var memory, passes uint32
	var lanes uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &passes, &lanes); err != nil {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false
	}
	hashing.Lock()
	defer hashing.Unlock()
	return subtle.ConstantTimeCompare(argon2.IDKey([]byte(password), salt, passes, memory, lanes, uint32(len(want))), want) == 1
}

// A name ends up in the prompt of the shell and under a character of the map.
var nameRule = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{1,15}$`)

func ValidName(name string) bool { return nameRule.MatchString(name) }

func ValidPassword(p string) bool { return len(p) >= minPassword && len(p) <= maxPassword }

// throttle slows down whoever guesses passwords. Every guest arrives through
// the port-forward, with the same address, so it counts by username, and all
// the names together.
type throttle struct {
	mu    sync.Mutex
	tries map[string]tries
	now   func() time.Time
}

type tries struct {
	failed int
	until  time.Time
}

const (
	freeTries    = 5  // wrong passwords without a wait
	freeTriesAll = 20 // the same, for all the names together
	maxWait      = 5 * time.Minute
	forget       = 30 * time.Minute
	everyone     = "" // not a valid name
)

func newThrottle() *throttle { return &throttle{tries: map[string]tries{}, now: time.Now} }

// wait tells how long a name has to wait before the next attempt.
func (t *throttle) wait(name string) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	for k, v := range t.tries {
		if now.Sub(v.until) > forget {
			delete(t.tries, k)
		}
	}
	return max(t.tries[strings.ToLower(name)].until.Sub(now), t.tries[everyone].until.Sub(now), 0)
}

func (t *throttle) fail(name string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for key, free := range map[string]int{strings.ToLower(name): freeTries, everyone: freeTriesAll} {
		x := t.tries[key]
		x.failed++
		x.until = t.now()
		if over := x.failed - free; over >= 0 {
			x.until = x.until.Add(min(10*time.Second<<min(over, 10), maxWait))
		}
		t.tries[key] = x
	}
}

func (t *throttle) ok(name string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.tries, strings.ToLower(name))
}
