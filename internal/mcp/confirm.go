package mcp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

const confirmTTL = 10 * time.Minute

// confirmer makes a dangerous call happen in two steps. The first gives a
// ticket good for that very call: the same connection, tool, project and
// arguments, once, for ten minutes.
type confirmer struct {
	key  []byte
	mu   sync.Mutex
	used map[string]time.Time
}

func newConfirmer() *confirmer {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return &confirmer{key: key, used: map[string]time.Time{}}
}

func (c *confirmer) mac(expires, nonce, grantID, tool, projectID string, args map[string]any) string {
	b, _ := json.Marshal([]any{expires, nonce, grantID, tool, projectID, args}) // maps are written with sorted keys
	m := hmac.New(sha256.New, c.key)
	m.Write(b)
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (c *confirmer) issue(grantID, tool, projectID string, args map[string]any) string {
	nonce := make([]byte, 9)
	_, _ = rand.Read(nonce)
	n := base64.RawURLEncoding.EncodeToString(nonce)
	expires := strconv.FormatInt(time.Now().Add(confirmTTL).Unix(), 10)
	return expires + "." + n + "." + c.mac(expires, n, grantID, tool, projectID, args)
}

func (c *confirmer) redeem(ticket, grantID, tool, projectID string, args map[string]any) error {
	parts := strings.Split(ticket, ".")
	if len(parts) != 3 || !hmac.Equal([]byte(parts[2]), []byte(c.mac(parts[0], parts[1], grantID, tool, projectID, args))) {
		return fmt.Errorf("the confirmation is for another call, or the arguments changed")
	}
	expires, _ := strconv.ParseInt(parts[0], 10, 64)
	now := time.Now()
	if now.Unix() > expires {
		return fmt.Errorf("the confirmation expired")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, at := range c.used {
		if now.After(at) {
			delete(c.used, k)
		}
	}
	if _, seen := c.used[parts[1]]; seen {
		return fmt.Errorf("the confirmation was already used")
	}
	c.used[parts[1]] = time.Unix(expires, 0).Add(time.Minute)
	return nil
}

// once tells the first time of something from the ones right after it.
type once struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func (o *once) first(key string) bool {
	now := time.Now()
	o.mu.Lock()
	defer o.mu.Unlock()
	for k, at := range o.seen {
		if now.Sub(at) > confirmTTL {
			delete(o.seen, k)
		}
	}
	_, seen := o.seen[key]
	o.seen[key] = now
	return !seen
}
